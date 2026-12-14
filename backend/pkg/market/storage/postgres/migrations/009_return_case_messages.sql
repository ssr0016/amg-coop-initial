CREATE TABLE return_case_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id UUID NOT NULL REFERENCES return_cases(id),
    actor_id UUID NOT NULL REFERENCES accounts(id),
    request_id UUID NOT NULL,
    sender_role TEXT NOT NULL CHECK (sender_role IN ('member','staff')),
    kind TEXT NOT NULL CHECK (kind IN ('message','pickup','drop_off')),
    body TEXT NOT NULL CHECK (char_length(body) <= 1000),
    photo_type TEXT CHECK (photo_type IN ('image/jpeg','image/png','image/webp','image/gif')),
    photo BYTEA CHECK (octet_length(photo) BETWEEN 1 AND 524288),
    sent_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (case_id, actor_id, request_id),
    CHECK ((photo_type IS NULL) = (photo IS NULL)),
    CHECK (char_length(btrim(body)) > 0 OR (kind = 'message' AND photo IS NOT NULL)),
    CHECK (kind = 'message' OR sender_role = 'staff')
);

CREATE INDEX return_case_messages_timeline_idx ON return_case_messages (case_id, sent_at DESC, id DESC);
