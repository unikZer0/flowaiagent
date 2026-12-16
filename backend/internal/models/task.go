package models

import "time"

type Schedule struct {
	Kind     string     `json:"kind"`
	Timezone string     `json:"timezone"`
	Cron     string     `json:"cron,omitempty"`
	RunAt    *time.Time `json:"run_at,omitempty"`
}

type TaskInput struct {
	AgentID        string   `json:"agent_id"`
	Title          string   `json:"title"`
	InstructionRef string   `json:"instruction_ref"`
	Schedule       Schedule `json:"schedule"`
}

type Task struct {
	TaskInput
	DelayAfterConfirmationSeconds                                          int        `json:"delay_after_confirmation_seconds,omitempty"`
	ProposedInstructions                                                   string     `json:"proposed_instructions,omitempty"`
	ID                                                                     string     `json:"id"`
	Status                                                                 string     `json:"status"`
	NextRunAt                                                              *time.Time `json:"next_run_at"`
	LastRun                                                                *TaskRun   `json:"last_run,omitempty"`
	Version                                                                int64      `json:"version"`
	CompanyID, MemberID, DriveID, FileID, Digest, LineConnection, LineUser string     `json:"-"`
}

type TaskRun struct {
	ExecutionID string    `json:"execution_id"`
	At          time.Time `json:"at"`
	Status      string    `json:"status"`
}

type ChatMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type ChatSession struct {
	ID        string        `json:"id"`
	ExpiresAt time.Time     `json:"expires_at"`
	Messages  []ChatMessage `json:"messages"`
}
