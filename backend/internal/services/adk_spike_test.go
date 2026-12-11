package services

import (
	"context"
	"errors"
	"iter"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"
)

func TestGeminiTwoToolSpike(t *testing.T) {
	apiKey := os.Getenv("PROTOTYPE_TEST_AI_API_KEY")
	modelName := os.Getenv("PROTOTYPE_TEST_AI_MODEL")
	if apiKey == "" || modelName == "" {
		t.Skip("set PROTOTYPE_TEST_AI_API_KEY and PROTOTYPE_TEST_AI_MODEL for the live Gemini spike")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	llm, err := gemini.NewModel(ctx, modelName, &genai.ClientConfig{
		Backend: genai.BackendGeminiAPI,
		APIKey:  apiKey,
	})
	if err != nil {
		t.Fatalf("could not initialize Gemini (%T)", err)
	}
	verified, err := runToolSpike(ctx, t, llm, 6)
	if err != nil {
		t.Fatalf("ADK spike stopped (%T)", err)
	}
	if !verified {
		t.Fatal("Gemini did not pass the lookup result to the verification tool")
	}
}

func runToolSpike(ctx context.Context, t *testing.T, llm model.LLM, maxCalls int) (bool, error) {
	t.Helper()
	type lookupInput struct {
		ID string `json:"id"`
	}
	type codeResult struct {
		Code string `json:"code"`
	}
	type verification struct {
		Valid bool `json:"valid"`
	}
	const fixtureCode = "sample-72"
	var lookedUp, verified atomic.Bool
	lookup, err := functiontool.New(functiontool.Config{
		Name: "lookup_code", Description: "Look up the verification code for a synthetic record ID.",
	}, func(_ agent.Context, input lookupInput) (codeResult, error) {
		if input.ID != "example" {
			return codeResult{}, errors.New("unknown fixture ID")
		}
		lookedUp.Store(true)
		return codeResult{Code: fixtureCode}, nil
	})
	if err != nil {
		t.Fatal("could not register lookup tool")
	}
	verify, err := functiontool.New(functiontool.Config{
		Name: "verify_code", Description: "Check a verification code returned by lookup_code.",
	}, func(_ agent.Context, input codeResult) (verification, error) {
		if !lookedUp.Load() || input.Code != fixtureCode {
			return verification{}, errors.New("look up the fixture first and pass the returned code")
		}
		verified.Store(true)
		return verification{Valid: true}, nil
	})
	if err != nil {
		t.Fatal("could not register verification tool")
	}

	var calls atomic.Int32
	root, err := llmagent.New(llmagent.Config{
		Name:                  "fixture_spike",
		Model:                 llm,
		Tools:                 []tool.Tool{lookup, verify},
		GenerateContentConfig: &genai.GenerateContentConfig{MaxOutputTokens: 2048},
		BeforeToolCallbacks: []llmagent.BeforeToolCallback{
			func(_ agent.Context, _ tool.Tool, _ map[string]any) (map[string]any, error) {
				if calls.Add(1) > 4 {
					return nil, errors.New("tool call budget exhausted")
				}
				return nil, nil
			},
		},
	})
	if err != nil {
		t.Fatal("could not initialize spike agent")
	}
	sessions := session.InMemoryService()
	const appName, userID = "workforce_spike", "fixture_user"
	created, err := sessions.Create(ctx, &session.CreateRequest{AppName: appName, UserID: userID})
	if err != nil {
		t.Fatal("could not create spike session")
	}
	engine, err := runner.New(runner.Config{AppName: appName, Agent: root, SessionService: sessions})
	if err != nil {
		t.Fatal("could not initialize the ADK runner")
	}
	prompt := genai.NewContentFromText("Look up the code for record example, then verify the returned code.", genai.RoleUser)
	for _, err := range engine.Run(ctx, userID, created.Session.ID(), prompt, agent.RunConfig{MaxLLMCalls: maxCalls}) {
		if err != nil {
			return verified.Load(), err
		}
	}
	return verified.Load(), ctx.Err()
}

type spikeModel func(context.Context, *model.LLMRequest) (*genai.Content, error)

func (spikeModel) Name() string { return "scripted_spike" }

func (m spikeModel) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		content, err := m(ctx, req)
		yield(&model.LLMResponse{Content: content}, err)
	}
}

func TestADKToolRoundTrip(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		name := "valid"
		if malformed {
			name = "malformed"
		}
		t.Run(name, func(t *testing.T) {
			calls := 0
			llm := spikeModel(func(_ context.Context, req *model.LLMRequest) (*genai.Content, error) {
				calls++
				switch calls {
				case 1:
					var id any = "example"
					if malformed {
						id = []string{"wrong type"}
					}
					return spikeToolCall("lookup_code", map[string]any{"id": id}), nil
				case 2:
					last := req.Contents[len(req.Contents)-1]
					response := last.Parts[0].FunctionResponse
					if response == nil || response.Name != "lookup_code" {
						return nil, errors.New("missing lookup tool response")
					}
					if malformed {
						if response.Response["error"] == nil {
							return nil, errors.New("malformed arguments were accepted")
						}
						return genai.NewContentFromText("Invalid input", genai.RoleModel), nil
					}
					return spikeToolCall("verify_code", map[string]any{"code": response.Response["code"]}), nil
				default:
					return genai.NewContentFromText("Done", genai.RoleModel), nil
				}
			})
			verified, err := runToolSpike(t.Context(), t, llm, 3)
			if err != nil || verified == malformed {
				t.Fatalf("verified=%t, error=%v", verified, err)
			}
		})
	}
}

func TestADKSpikeRunLimits(t *testing.T) {
	t.Run("model budget", func(t *testing.T) {
		llm := spikeModel(func(context.Context, *model.LLMRequest) (*genai.Content, error) {
			return spikeToolCall("lookup_code", map[string]any{"id": "example"}), nil
		})
		if _, err := runToolSpike(t.Context(), t, llm, 1); !errors.Is(err, agent.ErrLLMCallsLimitExceeded) {
			t.Fatalf("expected model call budget error, got %v", err)
		}
	})
	t.Run("deadline cancels active model call", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		llm := spikeModel(func(ctx context.Context, _ *model.LLMRequest) (*genai.Content, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		if _, err := runToolSpike(ctx, t, llm, 3); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected deadline error, got %v", err)
		}
	})
}

func spikeToolCall(name string, args map[string]any) *genai.Content {
	return &genai.Content{
		Role: genai.RoleModel,
		Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{
			Name: name,
			Args: args,
		}}},
	}
}
