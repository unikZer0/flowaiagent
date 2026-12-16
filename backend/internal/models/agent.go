package models

const (
	SearchGmailMessages = "search_gmail_messages"
	ReadGmailMessage    = "read_gmail_message"
)

func IsGmailTool(id string) bool {
	return id == SearchGmailMessages || id == ReadGmailMessage || id == SendGmailMessage
}

const OpenAIModel = "gpt-4.1-mini"

type AgentInput struct {
	Name              string   `json:"name"`
	Instructions      string   `json:"instructions"`
	ModelConnectionID string   `json:"model_connection_id"`
	Model             string   `json:"model"`
	ToolIDs           []string `json:"tool_ids"`
	ConnectionIDs     []string `json:"connection_ids"`
}

type Agent struct {
	AgentInput
	ID      string `json:"id"`
	Active  bool   `json:"active"`
	Version int64  `json:"version"`
}
