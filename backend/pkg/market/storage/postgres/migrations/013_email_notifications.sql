CREATE TABLE email_notifications (
    event_key TEXT PRIMARY KEY,
    recipient TEXT NOT NULL CHECK (recipient <> ''),
    subject TEXT NOT NULL CHECK (subject <> ''),
    body TEXT NOT NULL CHECK (body <> ''),
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'accepted', 'failed')),
    attempts BIGINT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    last_error TEXT,
    CHECK ((state = 'pending') = (finished_at IS NULL))
);

CREATE INDEX email_notifications_due_idx ON email_notifications (next_attempt_at, event_key)
    WHERE state = 'pending';

CREATE TABLE local_email_inbox (
    event_key TEXT PRIMARY KEY,
    recipient TEXT NOT NULL,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
