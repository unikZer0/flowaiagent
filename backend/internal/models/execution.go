package models

import "time"

type Execution struct {
	SessionID        *string   `json:"session_id,omitempty"`
	TaskID           *string   `json:"task_id,omitempty"`
	ScheduleProposal *Task     `json:"schedule_proposal,omitempty"`
	ID               string    `json:"id"`
	AgentID          string    `json:"agent_id"`
	Channel          string    `json:"channel"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	ResultRef        *string   `json:"result_ref,omitempty"`
	ErrorCode        *string   `json:"error_code,omitempty"`
}
