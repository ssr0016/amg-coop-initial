ALTER TABLE return_cases ADD UNIQUE (id, order_id);

CREATE TABLE return_case_items (
    case_id UUID NOT NULL,
    order_id UUID NOT NULL,
    product_id TEXT NOT NULL,
    requested_quantity INTEGER NOT NULL CHECK (requested_quantity > 0),
    approved_quantity INTEGER CHECK (approved_quantity BETWEEN 0 AND requested_quantity),
    PRIMARY KEY (case_id, product_id),
    FOREIGN KEY (case_id, order_id) REFERENCES return_cases(id, order_id),
    FOREIGN KEY (order_id, product_id) REFERENCES order_items(order_id, product_id)
);
