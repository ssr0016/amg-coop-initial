ALTER TABLE return_events
    DROP CONSTRAINT return_events_action_check,
    ADD CONSTRAINT return_events_action_check CHECK (action IN (
        'submit','approve','reject','record_payment','correct_payment','reconcile',
        'approve_replacement','issue_replacement','confirm_replacement','offer_refund','accept_refund_offer',
        'attach_payment_evidence','share_payment_evidence'
    ));

CREATE TABLE return_payment_evidence (
    case_id UUID PRIMARY KEY REFERENCES return_refunds(case_id),
    original_type TEXT NOT NULL CHECK (original_type IN ('image/jpeg','image/png')),
    original_photo BYTEA NOT NULL CHECK (octet_length(original_photo) BETWEEN 1 AND 5242880),
    shared_type TEXT CHECK (shared_type IN ('image/jpeg','image/png')),
    shared_photo BYTEA CHECK (octet_length(shared_photo) BETWEEN 1 AND 5242880),
    CHECK ((shared_type IS NULL) = (shared_photo IS NULL)),
    CHECK (shared_photo IS DISTINCT FROM original_photo)
);
