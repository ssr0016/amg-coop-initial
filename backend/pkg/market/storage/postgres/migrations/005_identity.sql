ALTER TABLE accounts
    ADD COLUMN username TEXT UNIQUE CHECK (username ~ '^[a-z0-9._-]{1,64}$'),
    ADD COLUMN bootstrap_admin BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE accounts SET bootstrap_admin = TRUE WHERE role = 'admin';

ALTER TABLE accounts
    DROP CONSTRAINT accounts_check,
    ADD CONSTRAINT accounts_identity_check CHECK (
        (role = 'member' AND (member_id IS NOT NULL OR username IS NOT NULL))
        OR (role = 'admin' AND status = 'approved')
    ),
    ADD CONSTRAINT accounts_bootstrap_admin_check CHECK (NOT bootstrap_admin OR role = 'admin');

CREATE TABLE refresh_families (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE refresh_tokens (
    hash BYTEA PRIMARY KEY,
    family_id BIGINT NOT NULL REFERENCES refresh_families(id) ON DELETE CASCADE,
    consumed BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE INDEX sessions_account_idx ON sessions (account_id);
CREATE INDEX refresh_families_account_idx ON refresh_families (account_id);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family_id);
