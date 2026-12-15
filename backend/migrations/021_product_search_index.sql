-- Product search matches any part of the name (ILIKE '%word%'), which a
-- normal index can't help with, so every search read the whole table.
-- A trigram index lets Postgres find matching names directly.
-- pg_trgm ships with Postgres and is a trusted extension, so the database
-- owner can enable it without superuser rights.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX IF NOT EXISTS products_name_trgm_idx
    ON products USING gin (name gin_trgm_ops)
    WHERE archived_at IS NULL;
