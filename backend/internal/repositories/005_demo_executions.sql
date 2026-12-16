CREATE TABLE IF NOT EXISTS demo_executions (
    id uuid PRIMARY KEY,
    company_id uuid NOT NULL REFERENCES demo_companies(id),
    member_id uuid NOT NULL REFERENCES demo_members(id),
    agent_id uuid NOT NULL REFERENCES demo_agents(id),
    request_key text NOT NULL,
    request_digest bytea NOT NULL,
    status text NOT NULL DEFAULT 'queued',
    created_at timestamptz NOT NULL DEFAULT now(),
    lease_until timestamptz,
    cancel_requested boolean NOT NULL DEFAULT false,
    result_ref text,
    error_code text,
    UNIQUE (company_id, member_id, agent_id, request_key)
);
CREATE INDEX IF NOT EXISTS demo_executions_queue_idx ON demo_executions (created_at) WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS demo_executions_lease_idx ON demo_executions (lease_until) WHERE status = 'running';
CREATE TABLE IF NOT EXISTS demo_gmail_approvals (
    execution_id uuid PRIMARY KEY REFERENCES demo_executions(id),
    drive_id uuid NOT NULL REFERENCES demo_connections(id),
    gmail_id uuid NOT NULL REFERENCES demo_connections(id),
    agent_version bigint NOT NULL,
    proposal_ref text NOT NULL,
    digest text NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','consumed')),
    expires_at timestamptz NOT NULL,
    decided_at timestamptz
);
ALTER TABLE demo_gmail_approvals ADD COLUMN IF NOT EXISTS decided_at timestamptz;

ALTER TABLE demo_gmail_approvals ADD COLUMN IF NOT EXISTS action_type text NOT NULL
    DEFAULT 'send_gmail_message' CHECK (action_type IN ('send_gmail_message','prepare_google_update'));
ALTER TABLE demo_gmail_approvals ALTER COLUMN gmail_id DROP NOT NULL;
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='demo_gmail_approvals'::regclass AND conname='demo_approval_supported_action' AND pg_get_constraintdef(oid) LIKE '%change_odoo_task%') THEN
  ALTER TABLE demo_gmail_approvals DROP CONSTRAINT IF EXISTS demo_approval_supported_action;
  ALTER TABLE demo_gmail_approvals DROP CONSTRAINT IF EXISTS demo_gmail_approvals_action_type_check;
  ALTER TABLE demo_gmail_approvals ADD CONSTRAINT demo_approval_supported_action CHECK (action_type IN ('send_gmail_message','prepare_google_update','create_calendar_event','change_odoo_task'));
 END IF;
END $$;
