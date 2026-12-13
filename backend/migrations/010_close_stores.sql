-- Deleting a store used to delete its orders too: customers lost their order
-- history and the shop lost its sales records. A store is now closed
-- instead: it is hidden, detached from its seller, and its orders stay.
ALTER TABLE stores ADD COLUMN closed_at TIMESTAMPTZ;

-- A closed store has no owner, so the seller no longer reaches it and may
-- open a new store. An open store always has one: a seller whose store is
-- open can't be deleted until the store is closed (no silent cascade).
ALTER TABLE stores ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE stores DROP CONSTRAINT stores_user_id_fkey;
ALTER TABLE stores ADD CONSTRAINT stores_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE stores ADD CONSTRAINT stores_owner_iff_open
    CHECK ((closed_at IS NULL) = (user_id IS NOT NULL));

-- A closed store frees its web address. Same name as before, so the
-- friendly "already taken" message still matches.
ALTER TABLE stores DROP CONSTRAINT stores_slug_key;
CREATE UNIQUE INDEX stores_slug_key ON stores (slug) WHERE closed_at IS NULL;

-- The database itself now refuses to delete a store that has orders or
-- products, so no code path can wipe them out by accident.
ALTER TABLE orders DROP CONSTRAINT orders_store_id_fkey;
ALTER TABLE orders ADD CONSTRAINT orders_store_id_fkey
    FOREIGN KEY (store_id) REFERENCES stores(id) ON DELETE RESTRICT;
ALTER TABLE products DROP CONSTRAINT products_store_id_fkey;
ALTER TABLE products ADD CONSTRAINT products_store_id_fkey
    FOREIGN KEY (store_id) REFERENCES stores(id) ON DELETE RESTRICT;
