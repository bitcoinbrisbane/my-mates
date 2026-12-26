-- Mates Parking pays the council or towing yard itself, so a claim says who
-- to pay and by when, and a payment keeps the day, the amount and their receipt.
-- Claims from before this have no issuer or due date.
ALTER TABLE claims
    ADD COLUMN issuer         text CHECK (issuer <> ''),
    ADD COLUMN due_on         date,
    ADD COLUMN paid_on        date,
    ADD COLUMN paid_cents     integer CHECK (paid_cents > 0),
    ADD COLUMN receipt_number text CHECK (receipt_number <> '');
UPDATE claims c SET paid_on = (paid_at AT TIME ZONE 'Australia/Brisbane')::date, paid_cents = payable_cents,
    receipt_number = coalesce((SELECT nullif(e.note, '') FROM claim_events e WHERE e.claim_id = c.id AND e.kind = 'PAID' ORDER BY e.id DESC LIMIT 1), 'Not recorded')
    WHERE paid_at IS NOT NULL;
-- paid_at is when the payment was written down, paid_on the day it was made.
ALTER TABLE claims ADD CHECK (num_nulls(paid_at, paid_on, paid_cents, receipt_number) IN (0, 4));

-- Two issuers can use the same notice number, so a fine is the pair.
DROP INDEX one_claim_per_fine;
CREATE UNIQUE INDEX one_claim_per_fine ON claims (lower(issuer), reference) WHERE status <> 'DECLINED';
