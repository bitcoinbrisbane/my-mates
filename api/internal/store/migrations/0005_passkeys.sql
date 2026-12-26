-- Someone who can sign in. They become a member, with the same id, when they
-- sign up for cover.
CREATE TABLE users (
    id         text PRIMARY KEY,
    name       text NOT NULL CHECK (name <> ''),
    created_at timestamptz NOT NULL
);

CREATE TABLE passkeys (
    id           bytea PRIMARY KEY, -- the credential's id
    user_id      text NOT NULL REFERENCES users (id),
    -- The public key and counters, as the WebAuthn library keeps them. No secrets.
    credential   jsonb NOT NULL,
    created_at   timestamptz NOT NULL,
    last_used_at timestamptz
);
CREATE INDEX ON passkeys (user_id);

-- Admins are added here by hand and in no other way:
--   INSERT INTO admins (user_id) VALUES ('...');
CREATE TABLE admins (
    user_id  text PRIMARY KEY REFERENCES users (id),
    added_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY, -- SHA-256 of the token in the cookie
    user_id    text NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);
CREATE INDEX ON sessions (user_id);

-- A registration or sign-in that has begun and not finished.
CREATE TABLE ceremonies (
    id         text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    data       jsonb NOT NULL,
    expires_at timestamptz NOT NULL
);
