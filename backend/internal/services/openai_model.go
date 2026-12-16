package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"net/http"
	"strings"

	"flow-ai-workforce/backend/internal/models"
	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

const openAIModelName = models.OpenAIModel

type openAIModel struct {
	key      string
	client   *http.Client
	endpoint string
}

func newOpenAIModel(key string) *openAIModel {
	return &openAIModel{key: key, endpoint: "https://api.openai.com/v1/chat/completions", client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (*openAIModel) Name() string { return openAIModelName }

type openAICall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}
type openAIMessage struct {
	Role       string       `json:"role"`
	Content    string       `json:"content,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
	ToolCalls  []openAICall `json:"tool_calls,omitempty"`
}

func openAIMessages(req *model.LLMRequest) ([]openAIMessage, error) {
	messages := []openAIMessage{}
	history := req.Contents
	if req.Config != nil && req.Config.SystemInstruction != nil {
		messages = append(messages, openAIMessage{Role: "system", Content: contentText(req.Config.SystemInstruction)})
	}
	calls := map[string][]string{}
	for _, content := range history {
		if content == nil {
			continue
		}
		msg := openAIMessage{Role: "user", Content: contentText(content)}
		if content.Role == "model" {
			msg.Role = "assistant"
		}
		for _, part := range content.Parts {
			if part == nil {
				continue
			}
			if call := part.FunctionCall; call != nil {
				args, err := json.Marshal(call.Args)
				if err != nil {
					return nil, err
				}
				if call.ID == "" {
					return nil, errors.New("OpenAI tool call is missing an ID")
				}
				var wire openAICall
				wire.ID, wire.Type = call.ID, "function"
				wire.Function.Name, wire.Function.Arguments = call.Name, string(args)
				msg.Role = "assistant"
				msg.ToolCalls = append(msg.ToolCalls, wire)
				calls[call.Name] = append(calls[call.Name], call.ID)
			}
			if response := part.FunctionResponse; response != nil {
				result, err := json.Marshal(response.Response)
				if err != nil {
					return nil, err
				}
				id := response.ID
				pending := calls[response.Name]
				if id == "" && len(pending) > 0 {
					id = pending[0]
				}
				if id == "" {
					return nil, errors.New("OpenAI tool response is missing its call ID")
				}
				for i, callID := range pending {
					if id == callID {
						calls[response.Name] = append(pending[:i], pending[i+1:]...)
						break
					}
				}
				messages = append(messages, openAIMessage{Role: "tool", ToolCallID: id, Content: string(result)})
			}
		}
		if msg.Content != "" || len(msg.ToolCalls) > 0 {
			messages = append(messages, msg)
		}
	}
	return messages, nil
}

func contentText(content *genai.Content) string {
	var text strings.Builder
	for _, part := range content.Parts {
		if part != nil && !part.Thought {
			text.WriteString(part.Text)
		}
	}
	return text.String()
}

func (m *openAIModel) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		response, err := m.complete(ctx, req)
		yield(response, err)
	}
}

func (m *openAIModel) complete(ctx context.Context, request *model.LLMRequest) (*model.LLMResponse, error) {
	messages, err := openAIMessages(request)
	if err != nil {
		return nil, err
	}
	input := map[string]any{"model": m.Name(), "messages": messages, "store": false}
	if request.Config != nil {
		var tools []any
		for _, tool := range request.Config.Tools {
			for _, fn := range tool.FunctionDeclarations {
				parameters := fn.ParametersJsonSchema
				if parameters == nil {
					parameters = map[string]any{"type": "object", "properties": map[string]any{}}
				}
				tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": fn.Name, "description": fn.Description, "parameters": parameters}})
			}
		}
		if len(tools) > 0 {
			input["tools"] = tools
			input["parallel_tool_calls"] = false
		}
		if max := request.Config.MaxOutputTokens; max > 0 {
			input["max_completion_tokens"] = max
		}
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+m.key)
	req.Header.Set("Content-Type", "application/json")
	response, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, genai.APIError{Code: response.StatusCode, Message: "OpenAI request failed"}
	}
	var result struct {
		Choices []struct {
			Message      openAIMessage
			FinishReason string `json:"finish_reason"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&result); err != nil {
		return nil, err
	}
	if len(result.Choices) == 0 {
		return nil, errors.New("OpenAI returned no completion")
	}
	choice := result.Choices[0]
	if choice.FinishReason != "stop" && choice.FinishReason != "tool_calls" {
		return nil, errors.New("OpenAI completion ended before a usable response")
	}
	content := &genai.Content{Role: "model"}
	if choice.Message.Content != "" {
		content.Parts = append(content.Parts, &genai.Part{Text: choice.Message.Content})
	}
	for _, call := range choice.Message.ToolCalls {
		var args map[string]any
		if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
			return nil, err
		}
		content.Parts = append(content.Parts, &genai.Part{FunctionCall: &genai.FunctionCall{ID: call.ID, Name: call.Function.Name, Args: args}})
	}
	return &model.LLMResponse{Content: content, TurnComplete: true, FinishReason: genai.FinishReasonStop}, nil
}
