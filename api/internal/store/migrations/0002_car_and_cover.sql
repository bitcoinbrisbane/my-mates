-- Which state or territory issued the plate. Members from before this were all in Queensland.
ALTER TABLE members ADD COLUMN state text NOT NULL DEFAULT 'QLD'
    CHECK (state IN ('ACT', 'NSW', 'NT', 'QLD', 'SA', 'TAS', 'VIC', 'WA'));
ALTER TABLE members ALTER COLUMN state DROP DEFAULT;

-- A session keeps the car and cover it started with. Claims are judged on
-- those, so changing either after a fine changes nothing about that fine.
ALTER TABLE parking_sessions
    ADD COLUMN plate text,
    ADD COLUMN state text CHECK (state IN ('ACT', 'NSW', 'NT', 'QLD', 'SA', 'TAS', 'VIC', 'WA')),
    ADD COLUMN size  text CHECK (size IN ('SMALL', 'MEDIUM', 'LARGE'));
UPDATE parking_sessions p SET plate = m.plate, state = m.state, size = m.size FROM members m WHERE m.id = p.member_id;
ALTER TABLE parking_sessions
    ALTER COLUMN plate SET NOT NULL,
    ALTER COLUMN state SET NOT NULL,
    ALTER COLUMN size  SET NOT NULL;
