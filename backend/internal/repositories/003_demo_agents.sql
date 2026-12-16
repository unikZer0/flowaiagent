CREATE UNIQUE INDEX IF NOT EXISTS demo_connections_company_id_unique
    ON demo_connections (company_id, id);

CREATE TABLE IF NOT EXISTS demo_agents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES demo_companies(id),
    name text NOT NULL,
    instructions text NOT NULL,
    model_connection_id uuid NOT NULL,
    model text NOT NULL,
    tool_ids text[] NOT NULL,
    connection_ids text[] NOT NULL,
    active boolean NOT NULL DEFAULT false,
    version bigint NOT NULL DEFAULT 1,
    request_key text NOT NULL,
    request_digest bytea NOT NULL,
    UNIQUE (company_id, request_key),
    FOREIGN KEY (company_id, model_connection_id) REFERENCES demo_connections (company_id, id)
);

CREATE INDEX IF NOT EXISTS demo_agents_company_connection_idx
    ON demo_agents (company_id, model_connection_id);

ALTER TABLE demo_agents ADD COLUMN IF NOT EXISTS deleted_at timestamptz;
