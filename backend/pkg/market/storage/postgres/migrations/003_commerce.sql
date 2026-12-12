CREATE TABLE carts (
    account_id UUID PRIMARY KEY REFERENCES accounts(id),
    revision BIGINT NOT NULL DEFAULT 0 CHECK (revision >= 0)
);

CREATE TABLE cart_items (
    account_id UUID NOT NULL REFERENCES carts(account_id) ON DELETE CASCADE,
    product_id TEXT NOT NULL REFERENCES products(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (account_id, product_id)
);

CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES accounts(id),
    cart_revision BIGINT NOT NULL CHECK (cart_revision >= 0),
    address TEXT NOT NULL CHECK (char_length(address) BETWEEN 1 AND 500),
    total_cents BIGINT NOT NULL CHECK (total_cents > 0),
    payment_method TEXT NOT NULL CHECK (payment_method = 'cod'),
    status TEXT NOT NULL CHECK (status = 'confirmed'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (account_id, cart_revision)
);

CREATE INDEX orders_created_at_idx ON orders (created_at DESC, id DESC);
CREATE INDEX orders_member_created_at_idx ON orders (account_id, created_at DESC, id DESC);

CREATE TABLE order_items (
    order_id UUID NOT NULL REFERENCES orders(id),
    product_id TEXT NOT NULL,
    name TEXT NOT NULL,
    price_cents INTEGER NOT NULL CHECK (price_cents > 0),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (order_id, product_id)
);
