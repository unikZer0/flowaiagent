package services

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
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
	for _, err := range engine.Run(ctx, userID, created.Session.ID(), prompt, agent.RunConfig{MaxLLMCalls: 6}) {
		if err != nil {
			t.Fatalf("ADK spike stopped (%T)", err)
		}
	}
	if !verified.Load() {
		t.Fatal("Gemini did not pass the lookup result to the verification tool")
	}
}
