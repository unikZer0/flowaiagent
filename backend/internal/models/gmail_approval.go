package models

import "time"

const SendGmailMessage = "send_gmail_message"

type GmailDraft struct {
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Body    string   `json:"body"`
}

const PrepareGoogleUpdate = "prepare_google_update"

type DocumentEdit struct {
	DocumentID  string `json:"document_id"`
	RevisionID  string `json:"revision_id"`
	ExactText   string `json:"exact_text"`
	Replacement string `json:"replacement"`
}

const CreateCalendarEvent = "create_calendar_event"

type CalendarEvent struct {
	Title    string   `json:"title"`
	Start    string   `json:"start"`
	End      string   `json:"end"`
	Timezone string   `json:"timezone"`
	Guests   []string `json:"guests"`
}

const ChangeOdooTask = "change_odoo_task"

type OdooTaskChange struct {
	Action                string `json:"action"`
	RecordID              int64  `json:"record_id,omitempty"`
	ProjectID             int64  `json:"project_id,omitempty"`
	Name                  string `json:"name,omitempty"`
	StageID               int64  `json:"stage_id,omitempty"`
	PreviousName          string `json:"previous_name,omitempty"`
	PreviousStageID       int64  `json:"previous_stage_id,omitempty"`
	Revision              string `json:"revision,omitempty"`
	ConnectionFingerprint string `json:"connection_fingerprint,omitempty"`
}

type GmailApproval struct {
	OdooTaskChange                                 *OdooTaskChange `json:"odoo_task_change,omitempty"`
	CalendarEvent                                  *CalendarEvent  `json:"calendar_event,omitempty"`
	ID                                             string          `json:"id"`
	ExecutionID                                    string          `json:"execution_id"`
	ActionType                                     string          `json:"action_type"`
	ProposalRef                                    string          `json:"proposal_ref"`
	Digest                                         string          `json:"action_digest"`
	Status                                         string          `json:"status"`
	ExpiresAt                                      time.Time       `json:"expires_at"`
	Version                                        int64           `json:"version"`
	Preview                                        *GmailDraft     `json:"gmail_message,omitempty"`
	DocumentEdit                                   *DocumentEdit   `json:"document_edit,omitempty"`
	CompanyID, MemberID, AgentID, DriveID, GmailID string          `json:"-"`
	AgentVersion                                   int64           `json:"-"`
}
