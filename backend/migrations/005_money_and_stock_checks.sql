-- Defense in depth: the database itself refuses impossible values, even if
-- a bug in the application lets one through.
--
-- NOT VALID applies the rule to every new or changed row without scanning
-- (or failing on) rows that already exist. After cleaning old data, run
-- ALTER TABLE ... VALIDATE CONSTRAINT ... to check those too.

ALTER TABLE products
    ADD CONSTRAINT products_price_non_negative CHECK (price >= 0) NOT VALID,
    ADD CONSTRAINT products_stock_non_negative CHECK (stock_quantity >= 0) NOT VALID;

ALTER TABLE orders
    ADD CONSTRAINT orders_total_non_negative CHECK (total >= 0) NOT VALID;

ALTER TABLE order_items
    ADD CONSTRAINT order_items_quantity_positive CHECK (quantity > 0) NOT VALID,
    ADD CONSTRAINT order_items_price_non_negative CHECK (price_at_purchase >= 0) NOT VALID;
