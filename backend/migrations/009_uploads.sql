-- Who uploaded each image, so each seller has an upload quota and images
-- no product uses any more can be deleted from disk. owner_id becomes NULL
-- when the seller is deleted, so their files can still be cleaned up.
CREATE TABLE uploads (
    filename   VARCHAR(64) PRIMARY KEY,
    owner_id   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    bytes      BIGINT      NOT NULL CHECK (bytes > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX uploads_owner_id_idx ON uploads (owner_id);
CREATE INDEX uploads_created_at_idx ON uploads (created_at);
