-- The password reset flow (internal/auth/reset.go) uses this table, but it was
-- never part of a migration, so forgot-password failed on a fresh database.
-- IF NOT EXISTS keeps this safe on databases where it was created by hand.
CREATE TABLE IF NOT EXISTS password_reset_tokens (
    id SERIAL PRIMARY KEY,
    token_hash VARCHAR(255) NOT NULL,
    subject_id VARCHAR(255) NOT NULL,
    role VARCHAR(20) NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    used BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_password_reset_tokens_token_hash ON password_reset_tokens (token_hash);
