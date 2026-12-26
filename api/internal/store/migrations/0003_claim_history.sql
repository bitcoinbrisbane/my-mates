ALTER TABLE claims
    -- The number on the fine or tow receipt, in capitals with nothing but letters
    -- and numbers. Claims from before this have none.
    ADD COLUMN reference      text CHECK (reference <> ''),
    ADD COLUMN decline_reason text CHECK (decline_reason <> ''),
    ADD COLUMN paid_at        timestamptz;
UPDATE claims SET decline_reason = 'No reason was recorded' WHERE status = 'DECLINED';
ALTER TABLE claims
    ADD CHECK ((status = 'DECLINED') = (decline_reason IS NOT NULL)),
    ADD CHECK (paid_at IS NULL OR status = 'APPROVED');
-- A fine can be claimed once. A declined claim doesn't stop another try.
CREATE UNIQUE INDEX one_claim_per_fine ON claims (reference) WHERE status <> 'DECLINED';

-- Everything that has happened to a claim. Rows are only ever added.
CREATE TABLE claim_events (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    claim_id text NOT NULL REFERENCES claims (id),
    kind     text NOT NULL CHECK (kind IN ('SUBMITTED', 'APPROVED', 'DECLINED', 'PAID')),
    by       text NOT NULL,
    at       timestamptz NOT NULL,
    -- The reason for a decision, or the payment's reference.
    note     text NOT NULL DEFAULT ''
);
CREATE INDEX ON claim_events (claim_id, id);
INSERT INTO claim_events (claim_id, kind, by, at) SELECT id, 'SUBMITTED', member_id, created_at FROM claims ORDER BY created_at;
INSERT INTO claim_events (claim_id, kind, by, at, note)
    SELECT id, status, decided_by, decided_at, coalesce(decline_reason, '') FROM claims WHERE status <> 'PENDING' ORDER BY decided_at;
