ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS session_id uuid;
CREATE TABLE IF NOT EXISTS demo_tasks (
 id uuid PRIMARY KEY,
 company_id uuid NOT NULL REFERENCES demo_companies(id),
 member_id uuid NOT NULL REFERENCES demo_members(id),
 agent_id uuid NOT NULL REFERENCES demo_agents(id),
 title text NOT NULL,
 drive_id uuid NOT NULL REFERENCES demo_connections(id),
 file_id text NOT NULL,
 digest text NOT NULL,
 schedule jsonb NOT NULL,
 status text NOT NULL CHECK(status IN ('pending_confirmation','active','paused','cancelled')),
 next_run_at timestamptz,
 version bigint NOT NULL DEFAULT 1,
 line_connection_id uuid REFERENCES demo_connections(id),
 line_user text
);
ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS task_id uuid REFERENCES demo_tasks(id);
ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS scheduled_for timestamptz;
CREATE UNIQUE INDEX IF NOT EXISTS demo_task_occurrence_unique ON demo_executions(task_id,scheduled_for);
CREATE INDEX IF NOT EXISTS demo_tasks_due ON demo_tasks(next_run_at) WHERE status='active';
CREATE INDEX IF NOT EXISTS demo_executions_task_idx ON demo_executions(task_id);
CREATE UNIQUE INDEX IF NOT EXISTS demo_session_active_job ON demo_executions(company_id,member_id,agent_id,session_id)
WHERE session_id IS NOT NULL AND status IN ('queued','running');
