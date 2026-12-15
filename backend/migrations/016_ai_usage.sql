-- Every AI call costs money. Each seller's calls are counted so one account
-- can't run up the bill (see graph/ai_quota.go for the limits).
CREATE TABLE ai_calls (
    id         BIGSERIAL   PRIMARY KEY,
    owner_id   INTEGER     NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       VARCHAR(20) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX ai_calls_owner_kind_time_idx ON ai_calls (owner_id, kind, created_at);
