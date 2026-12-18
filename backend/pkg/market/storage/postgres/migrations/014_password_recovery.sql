ALTER TABLE accounts ADD COLUMN credential_version BIGINT NOT NULL DEFAULT 1 CHECK (credential_version > 0);

CREATE TABLE password_reset_requests (
    account_id UUID PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    token_hash BYTEA UNIQUE NOT NULL CHECK (octet_length(token_hash) = 32),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

ALTER TABLE email_notifications ADD COLUMN encrypted_body BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN expires_at TIMESTAMPTZ;
