ALTER TABLE return_cases
    DROP CONSTRAINT return_cases_status_check,
    ADD CONSTRAINT return_cases_status_check CHECK (status IN (
        'pending','rejected','awaiting_payment','awaiting_reconciliation','reconciled',
        'awaiting_replacement','replacement_issued','replacement_received','refund_offered'
    ));

ALTER TABLE return_events
    DROP CONSTRAINT return_events_status_check,
    DROP CONSTRAINT return_events_action_check,
    ADD CONSTRAINT return_events_status_check CHECK (status IN (
        'pending','rejected','awaiting_payment','awaiting_reconciliation','reconciled',
        'awaiting_replacement','replacement_issued','replacement_received','refund_offered'
    )),
    ADD CONSTRAINT return_events_action_check CHECK (action IN (
        'submit','approve','reject','record_payment','correct_payment','reconcile',
        'approve_replacement','issue_replacement','confirm_replacement','offer_refund','accept_refund_offer'
    ));
