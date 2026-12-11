CREATE TABLE IF NOT EXISTS demo_connections (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES demo_companies(id),
    label text NOT NULL,
    request_key text NOT NULL,
    request_digest bytea NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'connected', 'invalid', 'revoked')),
    credential bytea,
    CHECK ((status = 'revoked') = (credential IS NULL)),
    UNIQUE (company_id, request_key)
);
CREATE INDEX IF NOT EXISTS demo_connections_company_id_idx ON demo_connections (company_id, id);
