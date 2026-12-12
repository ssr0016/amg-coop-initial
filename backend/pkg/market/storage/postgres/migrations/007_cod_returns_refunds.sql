CREATE TABLE return_cases (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL UNIQUE REFERENCES orders(id),
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 200),
    details TEXT NOT NULL DEFAULT '' CHECK (char_length(details) <= 1000),
    submitted_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','rejected','awaiting_payment','awaiting_reconciliation','reconciled')),
    rejection_reason TEXT CHECK (char_length(btrim(rejection_reason)) BETWEEN 1 AND 1000),
    version INTEGER NOT NULL CHECK (version > 0),
    CHECK ((status = 'rejected') = (rejection_reason IS NOT NULL))
);

CREATE INDEX return_cases_queue_idx ON return_cases (submitted_at DESC,id DESC);
CREATE INDEX return_cases_status_queue_idx ON return_cases (status,submitted_at DESC,id DESC);

CREATE TABLE return_refunds (
    case_id UUID PRIMARY KEY REFERENCES return_cases(id),
    approved_amount_cents BIGINT NOT NULL CHECK (approved_amount_cents > 0),
    paid_amount_cents BIGINT CHECK (paid_amount_cents = approved_amount_cents),
    method TEXT CHECK (method IN ('cash','transfer')),
    reference TEXT CHECK (char_length(btrim(reference)) BETWEEN 1 AND 120),
    paid_at TIMESTAMPTZ,
    reconciled_at TIMESTAMPTZ,
    CHECK ((paid_amount_cents IS NULL AND method IS NULL AND reference IS NULL AND paid_at IS NULL)
        OR (paid_amount_cents IS NOT NULL AND method IS NOT NULL AND reference IS NOT NULL AND paid_at IS NOT NULL)),
    CHECK (reconciled_at IS NULL OR paid_at IS NOT NULL),
    CONSTRAINT return_refunds_payment_reference_key UNIQUE (method,reference)
);

CREATE TABLE return_events (
    case_id UUID NOT NULL REFERENCES return_cases(id),
    version INTEGER NOT NULL CHECK (version > 0),
    actor_id UUID NOT NULL REFERENCES accounts(id),
    action TEXT NOT NULL CHECK (action IN ('submit','approve','reject','record_payment','correct_payment','reconcile')),
    occurred_at TIMESTAMPTZ NOT NULL,
    request_id UUID NOT NULL,
    input JSONB NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','rejected','awaiting_payment','awaiting_reconciliation','reconciled')),
    evidence JSONB NOT NULL,
    PRIMARY KEY (case_id,version),
    UNIQUE (case_id,actor_id,action,request_id)
);
