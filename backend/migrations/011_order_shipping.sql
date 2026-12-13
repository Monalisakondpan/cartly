-- Where an order is delivered. Before this, an order had no address and no
-- way to reach the buyer, so a seller couldn't ship it.
-- Saved on the order itself, so changing an address later can't rewrite
-- where past orders went. Nullable only because orders placed before this
-- change have none; the API requires an address for every new order.
ALTER TABLE orders
    ADD COLUMN ship_full_name   VARCHAR(100),
    ADD COLUMN ship_phone       VARCHAR(20),
    ADD COLUMN ship_line1       VARCHAR(200),
    ADD COLUMN ship_line2       VARCHAR(200),
    ADD COLUMN ship_city        VARCHAR(100),
    ADD COLUMN ship_postal_code VARCHAR(12),
    ADD COLUMN ship_country     VARCHAR(100);
