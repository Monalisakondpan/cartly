-- An admin can suspend a seller or customer account (and lift it again).
-- A suspended account can't log in or refresh a session, and a suspended
-- seller's store is hidden from shoppers and takes no orders. Nothing is
-- deleted, so orders and history stay intact.
ALTER TABLE users ADD COLUMN suspended_at TIMESTAMPTZ;
ALTER TABLE customers ADD COLUMN suspended_at TIMESTAMPTZ;
