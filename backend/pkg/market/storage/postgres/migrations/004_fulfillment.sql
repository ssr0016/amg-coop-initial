ALTER TABLE orders
    DROP CONSTRAINT orders_status_check,
    ADD COLUMN tracking_reference TEXT,
    ADD COLUMN cash_collected_at TIMESTAMPTZ,
    ADD CHECK (status IN ('confirmed', 'processing', 'shipped', 'completed', 'cancelled')),
    ADD CHECK ((tracking_reference IS NOT NULL) = (status IN ('shipped', 'completed'))),
    ADD CHECK (tracking_reference IS NULL OR char_length(tracking_reference) BETWEEN 1 AND 120),
    ADD CHECK ((cash_collected_at IS NOT NULL) = (status = 'completed'));
