-- Uploaded images kept in the database (UPLOAD_STORAGE=postgres), so several
-- API servers share them instead of each having its own disk.
CREATE TABLE IF NOT EXISTS upload_blobs (
    name         TEXT PRIMARY KEY,
    content_type TEXT NOT NULL,
    data         BYTEA NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
