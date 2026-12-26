-- An account is who signs in. A member is an account with a car and cover: its
-- members row, made at sign-up, has the same id. There is no foreign key, as the
-- development headers use members with no account.
CREATE TABLE accounts (
    id         text PRIMARY KEY,
    name       text NOT NULL CHECK (name <> ''),
    admin      boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL
);

CREATE TABLE passkeys (
    id           bytea PRIMARY KEY,
    account_id   text NOT NULL REFERENCES accounts (id),
    data         jsonb NOT NULL,
    created_at   timestamptz NOT NULL,
    last_used_at timestamptz
);
CREATE INDEX ON passkeys (account_id);

-- A passkey being made or used. Each is taken once.
CREATE TABLE passkey_challenges (
    id         text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    kind       text NOT NULL CHECK (kind IN ('CREATE', 'SIGN_IN')),
    data       jsonb NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX ON passkey_challenges (expires_at);

-- Only a hash of each token is kept, so a copy of this table can't sign anyone in.
CREATE TABLE sign_ins (
    token_hash bytea PRIMARY KEY,
    account_id text NOT NULL REFERENCES accounts (id),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX ON sign_ins (account_id);
