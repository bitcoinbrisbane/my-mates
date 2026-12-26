-- An account is who signs in. It becomes a member once it has a car and cover.
CREATE TABLE accounts (
    id         text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    name       text NOT NULL CHECK (name <> ''),
    admin      boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO accounts (id, name) SELECT id, name FROM members;
ALTER TABLE members DROP COLUMN name;
ALTER TABLE members ADD FOREIGN KEY (id) REFERENCES accounts (id);

CREATE TABLE passkeys (
    id           bytea PRIMARY KEY,
    account_id   text NOT NULL REFERENCES accounts (id),
    data         jsonb NOT NULL,
    created_at   timestamptz NOT NULL,
    last_used_at timestamptz
);
CREATE INDEX ON passkeys (account_id);

-- A sign-up or sign-in that has begun. Each is used once.
CREATE TABLE passkey_challenges (
    id         text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    kind       text NOT NULL CHECK (kind IN ('SIGN_UP', 'SIGN_IN')),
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
