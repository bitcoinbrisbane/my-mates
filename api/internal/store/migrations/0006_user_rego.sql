-- People now sign up with their rego, not their name: users.name holds the
-- number plate, and this is the state or territory that issued it. Users from
-- before this have a name there and no state.
ALTER TABLE users ADD COLUMN plate_state text
    CHECK (plate_state IN ('ACT', 'NSW', 'NT', 'QLD', 'SA', 'TAS', 'VIC', 'WA'));
