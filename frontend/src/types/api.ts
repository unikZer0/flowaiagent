// Shapes follow Flow_AI_Workforce_API.yml (V1.6). Fields marked "UI proposal"
// are not in the contract yet; the screens need them and they are only filled
// by mock data until the backend team agrees on them.

export interface ApiErrorBody {
  code: string;
  message: string;
  details: unknown;
}

export interface Company {
  id: string;
  name: string;
  timezone: string;
}

export interface LoginResult {
  access_token: string;
  token_type: "Bearer";
  expires_in: number;
}

export type ConnectionProvider =
  | "line"
  | "google"
  | "gemini"
  | "openai"
  | "gmail"
  | "anthropic"
  | "deepseek"
  | "qwen"
  | "odoo"
  | "microsoft";

export type ConnectionStatus = "pending" | "connected" | "invalid" | "revoked";

export interface Connection {
  id: string;
  provider: ConnectionProvider;
  label: string;
  status: ConnectionStatus;
  capabilities: string[];
}

export interface LineConnectionInput {
  provider: "line";
  label: string;
  channel_secret: string;
  channel_access_token: string;
}

export interface AiConnectionInput {
  provider: "gemini" | "openai" | "anthropic" | "deepseek" | "qwen";
  label: string;
  api_key: string;
}

export interface BindingCode {
  code: string;
  expires_at: string;
}

/** UI proposal: the department an assistant works for. Not in API contract V1.6 yet. */
export type DepartmentId = "ceo" | "sales" | "project" | "finance" | "hr" | "marketing" | "other";

export interface Agent {
  id: string;
  name: string;
  department?: DepartmentId;
  instructions: string;
  model_connection_id: string;
  model: string;
  tool_ids: string[];
  connection_ids: string[];
  active: boolean;
  version: number;
}

export type AgentInput = Omit<Agent, "id" | "active" | "version">;

export type ExecutionStatus =
  | "queued"
  | "running"
  | "waiting_for_information"
  | "waiting_for_approval"
  | "verifying"
  | "completed"
  | "failed"
  | "cancelled"
  | "needs_reconciliation";

export type StepState = "done" | "current" | "waiting" | "failed";

/** UI proposal: one plain-language step of a run, derived from tool calls. */
export interface ExecutionStep {
  id: string;
  label: string;
  detail?: string;
  tool: "line" | "drive" | "docs" | "ai" | "schedule" | "approval";
  state: StepState;
  at?: string;
}

export interface Execution {
  id: string;
  agent_id: string;
  task_id: string | null;
  session_id?: string;
  status: ExecutionStatus;
  created_at: string;
  result_ref: string | null;
  error_code: string | null;
  /** UI proposal: what the owner asked, as sent from LINE or the web. */
  request?: string;
  /** Channel that initiated the execution. */
  channel?: "line" | "web" | "routine";
  /** UI proposal: ordered steps for the activity view. */
  steps?: ExecutionStep[];
  /** The assistant's reply text (backend sends it as the envelope's `message`). */
  reply?: string;
  /** A schedule the assistant proposes; the owner confirms it on the Brief page. */
  schedule_proposal?: Task;
  /** UI proposal: a readable title and link for result_ref. */
  result?: { title: string; url: string; /** UI proposal: two-line summary shown on the overview. */ summary?: string };
}

export type ScheduleKind = "immediate" | "once" | "recurring";

export interface Task {
  id: string;
  agent_id: string;
  title: string;
  instruction_ref: string;
  schedule: { kind: ScheduleKind; run_at?: string; cron?: string; timezone: string };
  status: "pending_confirmation" | "active" | "paused" | "cancelled";
  next_run_at: string | null;
  proposed_instructions?: string;
  delay_after_confirmation_seconds?: number;
  version: number;
  /** UI proposal: the schedule written the way the owner said it. */
  schedule_text?: string;
  last_run?: { at: string; status: ExecutionStatus; execution_id?: string } | null;
}

export type TaskAction = "confirm" | "pause" | "resume" | "cancel";

export type ApprovalStatus = "pending" | "approved" | "rejected" | "expired" | "consumed";

/** UI proposal: one exact change the AI wants to make. */
export interface ProposedChange {
  section: string;
  before: string;
  after: string;
}

export interface Approval {
  id: string;
  execution_id: string;
  /** UI proposal: which assistant asked, so the page can show its department. */
  agent_id?: string;
  action_type: string;
  proposal_ref: string;
  action_digest: string;
  status: ApprovalStatus;
  expires_at: string;
  version: number;
  /** UI proposal fields resolved from proposal_ref for display. */
  document?: { title: string; url: string };
  summary?: string;
  changes?: ProposedChange[];
  /** Backend: an exact replacement prepared for a Google Doc. */
  document_edit?: { document_id: string; revision_id: string; exact_text: string; replacement: string };
  /** Backend: a Gmail message waiting to be sent. */
  gmail_message?: { to: string[]; subject: string; body: string };
  /** Backend: a calendar event waiting to be created. */
  odoo_task_change?: { action: "create" | "update"; record_id?: number; project_id?: number; name?: string; stage_id?: number; previous_name?: string; previous_stage_id?: number };
  calendar_event?: { title: string; start: string; end: string; timezone: string; guests: string[] };
  requested_at?: string;
}

export interface Paged<T> {
  items: T[];
  page: number;
  limit: number;
  total: number;
}
