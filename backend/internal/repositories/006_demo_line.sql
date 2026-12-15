CREATE TABLE IF NOT EXISTS demo_line_codes (
    digest bytea PRIMARY KEY,
    connection_id uuid NOT NULL REFERENCES demo_connections(id),
    member_id uuid NOT NULL REFERENCES demo_members(id),
    agent_id uuid NOT NULL REFERENCES demo_agents(id),
    expires_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS demo_line_bindings (
    connection_id uuid NOT NULL REFERENCES demo_connections(id),
    line_user text NOT NULL,
    member_id uuid NOT NULL REFERENCES demo_members(id),
    agent_id uuid NOT NULL REFERENCES demo_agents(id),
    PRIMARY KEY (connection_id, line_user),
    UNIQUE (connection_id, member_id)
);
ALTER TABLE demo_line_codes ADD COLUMN IF NOT EXISTS line_user text;

ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS line_connection_id uuid REFERENCES demo_connections(id);
ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS line_user text;
ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS line_delivery_at timestamptz;
ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS line_delivered boolean NOT NULL DEFAULT false;
ALTER TABLE demo_executions ADD COLUMN IF NOT EXISTS line_delivery_error text;
CREATE UNIQUE INDEX IF NOT EXISTS demo_line_event_idx ON demo_executions (line_connection_id, request_key)
WHERE line_connection_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS demo_line_delivery_idx ON demo_executions (created_at,id)
WHERE line_connection_id IS NOT NULL AND NOT line_delivered AND line_delivery_error IS NULL;
