package models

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
