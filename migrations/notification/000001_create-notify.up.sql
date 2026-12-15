CREATE TABLE IF NOT EXISTS tokens (
    token TEXT PRIMARY KEY,
    user_id UUID NOT NULL,
    at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tokens_user_id ON tokens (user_id);
