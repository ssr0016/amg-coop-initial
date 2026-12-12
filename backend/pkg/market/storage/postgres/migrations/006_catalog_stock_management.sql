ALTER TABLE products ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE stock_adjustments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id TEXT NOT NULL REFERENCES products(id),
    actor_id UUID NOT NULL REFERENCES accounts(id),
    request_id UUID NOT NULL,
    delta INTEGER NOT NULL CHECK (delta <> 0),
    resulting_stock INTEGER NOT NULL CHECK (resulting_stock >= 0),
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (product_id, actor_id, request_id)
);

CREATE INDEX stock_adjustments_history_idx ON stock_adjustments (product_id, id DESC);
CREATE INDEX order_items_product_idx ON order_items (product_id, order_id);
