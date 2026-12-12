-- Failed logins per account, so password guessing is limited per account
-- and not only per IP address (an attacker can use many IPs). The email is
-- stored as a SHA-256 hash: attempts on addresses that don't exist are
-- tracked the same way, without keeping what people typed.
CREATE TABLE login_attempts (
    role          VARCHAR(20) NOT NULL,
    email_hash    CHAR(64)    NOT NULL,
    failures      INTEGER     NOT NULL DEFAULT 0,
    last_failure  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_until  TIMESTAMPTZ,
    PRIMARY KEY (role, email_hash)
);

CREATE INDEX login_attempts_last_failure_idx ON login_attempts (last_failure);
