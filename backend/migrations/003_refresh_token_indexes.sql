-- Refresh tokens are looked up by hash on every refresh and logout, and
-- revoked per account on "log out everywhere" and password reset.
-- Without these indexes each of those is a full table scan.
CREATE UNIQUE INDEX IF NOT EXISTS idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_subject_role ON refresh_tokens (subject_id, role) WHERE revoked = false;
