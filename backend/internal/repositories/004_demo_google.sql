ALTER TABLE demo_connections ADD COLUMN IF NOT EXISTS provider text NOT NULL DEFAULT 'gemini';
