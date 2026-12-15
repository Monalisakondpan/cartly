-- Accounts confirm their email address before opening a store or placing
-- an order, so nobody can sign up with someone else's address. Existing
-- accounts are treated as confirmed.
ALTER TABLE users     ADD COLUMN email_verified_at TIMESTAMPTZ;
ALTER TABLE customers ADD COLUMN email_verified_at TIMESTAMPTZ;
UPDATE users     SET email_verified_at = NOW() WHERE email_verified_at IS NULL;
UPDATE customers SET email_verified_at = NOW() WHERE email_verified_at IS NULL;

CREATE TABLE email_verification_tokens (
    token_hash CHAR(64)    PRIMARY KEY,
    subject_id VARCHAR(64) NOT NULL,
    role       VARCHAR(20) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used       BOOLEAN     NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX email_verification_tokens_subject_idx ON email_verification_tokens (subject_id, role);
