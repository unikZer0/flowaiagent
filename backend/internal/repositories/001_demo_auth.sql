CREATE TABLE IF NOT EXISTS demo_companies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    timezone text NOT NULL,
    entitled boolean NOT NULL
);

CREATE TABLE IF NOT EXISTS demo_members (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES demo_companies(id),
    email text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    active boolean NOT NULL DEFAULT true
);

ALTER TABLE demo_members ALTER COLUMN email DROP NOT NULL;

CREATE TABLE IF NOT EXISTS demo_line_identities (
    channel_id text NOT NULL,
    line_subject text NOT NULL,
    member_id uuid NOT NULL UNIQUE REFERENCES demo_members(id),
    PRIMARY KEY (channel_id, line_subject)
);
