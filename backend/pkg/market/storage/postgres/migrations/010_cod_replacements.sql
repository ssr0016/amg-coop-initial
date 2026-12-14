ALTER TABLE return_cases
    ADD COLUMN preferred_resolution TEXT CHECK (preferred_resolution IN ('refund','replacement')),
    DROP CONSTRAINT return_cases_status_check,
    ADD CONSTRAINT return_cases_status_check CHECK (status IN (
        'pending','rejected','awaiting_payment','awaiting_reconciliation','reconciled',
        'awaiting_replacement','replacement_issued','replacement_received'
    ));

ALTER TABLE return_events
    DROP CONSTRAINT return_events_status_check,
    DROP CONSTRAINT return_events_action_check,
    ADD CONSTRAINT return_events_status_check CHECK (status IN (
        'pending','rejected','awaiting_payment','awaiting_reconciliation','reconciled',
        'awaiting_replacement','replacement_issued','replacement_received'
    )),
    ADD CONSTRAINT return_events_action_check CHECK (action IN (
        'submit','approve','reject','record_payment','correct_payment','reconcile',
        'approve_replacement','issue_replacement','confirm_replacement'
    ));

CREATE TABLE return_replacements (
    case_id UUID PRIMARY KEY REFERENCES return_cases(id),
    issued_at TIMESTAMPTZ NOT NULL,
    handoff_method TEXT NOT NULL CHECK (handoff_method IN ('delivery','pickup')),
    handoff_details TEXT NOT NULL DEFAULT '' CHECK (char_length(handoff_details) <= 1000),
    received_at TIMESTAMPTZ CHECK (received_at >= issued_at),
    receipt_note TEXT NOT NULL DEFAULT '' CHECK (char_length(receipt_note) <= 1000),
    CHECK (received_at IS NOT NULL OR receipt_note = '')
);
