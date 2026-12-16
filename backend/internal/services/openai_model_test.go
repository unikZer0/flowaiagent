package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"
)

func TestOpenAIModelWithADKTool(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("missing key")
		}
		var input struct {
			Messages []openAIMessage
			Tools    []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			if len(input.Tools) != 1 || !strings.Contains(input.Messages[0].Content, "Use the tool.") {
				t.Errorf("expected instructions and one tool, got %d tools and messages %+v", len(input.Tools), input.Messages)
			}
			_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"id":"call_fixture","type":"function","function":{"name":"lookup","arguments":"{}"}}]}}]}`))
			return
		}
		last := input.Messages[len(input.Messages)-1]
		if last.Role != "tool" || last.ToolCallID != "call_fixture" || last.Content == "" {
			t.Error("tool result was not bound to the OpenAI call")
		}
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"Tool result received."}}]}`))
	}))
	defer server.Close()
	m := newOpenAIModel("fixture")
	m.endpoint = server.URL
	lookup, err := functiontool.New(functiontool.Config{Name: "lookup", Description: "Look up a synthetic record"}, func(agent.Context, struct{}) (map[string]string, error) {
		return map[string]string{"value": "fixture"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := llmagent.New(llmagent.Config{Name: "test_agent", Instruction: "Use the tool.", Model: m, Tools: []tool.Tool{lookup}})
	if err != nil {
		t.Fatal(err)
	}
	sessions := session.InMemoryService()
	ctx := t.Context()
	created, err := sessions.Create(ctx, &session.CreateRequest{AppName: "test_app", UserID: "user"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := runner.New(runner.Config{AppName: "test_app", Agent: root, SessionService: sessions})
	if err != nil {
		t.Fatal(err)
	}
	var answer string
	for event, err := range run.Run(ctx, "user", created.Session.ID(), genai.NewContentFromText("Read the record", genai.RoleUser), agent.RunConfig{MaxLLMCalls: 4}) {
		if err != nil {
			t.Fatal(err)
		}
		if event.IsFinalResponse() && event.Content != nil {
			answer = contentText(event.Content)
		}
	}
	if calls != 2 || answer != "Tool result received." {
		t.Fatalf("calls=%d answer=%q", calls, answer)
	}
}
