CREATE TABLE members (
    id              text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    name            text NOT NULL,
    plate           text NOT NULL,
    size            text NOT NULL CHECK (size IN ('SMALL', 'MEDIUM', 'LARGE')),
    parks_per_month integer NOT NULL CHECK (parks_per_month > 0),
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE parking_sessions (
    id         text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    member_id  text NOT NULL REFERENCES members (id),
    location   text NOT NULL CHECK (location <> ''),
    started_at timestamptz NOT NULL,
    move_by    timestamptz NOT NULL CHECK (move_by > started_at),
    ended_at   timestamptz CHECK (ended_at >= started_at),
    UNIQUE (id, member_id)
);
CREATE INDEX ON parking_sessions (member_id, started_at);
-- A member can have only one session running.
CREATE UNIQUE INDEX one_running_session ON parking_sessions (member_id) WHERE ended_at IS NULL;

CREATE TABLE claims (
    id            text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    member_id     text NOT NULL,
    session_id    text NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('EXPIRED_METER', 'OVERSTAY', 'LOADING_ZONE', 'NO_STOPPING', 'TOWING')),
    amount_cents  integer NOT NULL CHECK (amount_cents > 0),
    payable_cents integer NOT NULL CHECK (payable_cents > 0 AND payable_cents <= amount_cents),
    happened_at   timestamptz NOT NULL,
    created_at    timestamptz NOT NULL,
    status        text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'DECLINED')),
    decided_by    text,
    decided_at    timestamptz,
    -- A claim's session has to belong to the same member.
    FOREIGN KEY (session_id, member_id) REFERENCES parking_sessions (id, member_id),
    CHECK ((status = 'PENDING') = (decided_at IS NULL)),
    CHECK ((decided_by IS NULL) = (decided_at IS NULL))
);
CREATE INDEX ON claims (member_id, created_at);
CREATE INDEX ON claims (status, created_at);
