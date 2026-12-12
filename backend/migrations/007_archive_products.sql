-- A product that has been ordered can't be deleted (order history points at
-- it), so it is archived instead: hidden from the store but kept.
ALTER TABLE products ADD COLUMN archived_at TIMESTAMPTZ;

-- The slug only needs to be unique among live products, so an archived
-- product doesn't block reusing its slug. Same name as before, so the
-- friendly "already exists" error message still matches.
ALTER TABLE products DROP CONSTRAINT products_store_id_slug_key;
CREATE UNIQUE INDEX products_store_id_slug_key ON products (store_id, slug) WHERE archived_at IS NULL;
