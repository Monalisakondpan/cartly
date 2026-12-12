-- Postgres does not index foreign keys automatically. Without these, listing
-- a store's orders, loading an order's items, or deleting a store/product
-- (which checks the referencing rows) scans the whole table.
CREATE INDEX IF NOT EXISTS idx_orders_store_id ON orders (store_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_orders_customer_id ON orders (customer_id);
CREATE INDEX IF NOT EXISTS idx_order_items_order_id ON order_items (order_id);
CREATE INDEX IF NOT EXISTS idx_order_items_product_id ON order_items (product_id);
CREATE INDEX IF NOT EXISTS idx_products_category_id ON products (category_id);
