-- links is the JSON list of endorsements that lead from the first machine of the person to this one, empty for the first
-- one itself. It is NULL while no machine of the person confirmed this one.
ALTER TABLE machines ADD COLUMN links TEXT;
UPDATE machines SET links = '[]';

-- The operator names a person when inviting another machine of theirs.
CREATE UNIQUE INDEX members_name ON members (name);

-- The open invitations. Whoever knows the secret behind hash redeems one once, and the row goes. Without a member it is
-- for a new person.
CREATE TABLE invitations (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    hash    BLOB NOT NULL UNIQUE,
    person  TEXT NOT NULL,
    member  BLOB REFERENCES members (id) ON DELETE SET NULL,
    expires INTEGER NOT NULL
) STRICT;

-- The machines that were removed. Their keys never come in again.
CREATE TABLE removed (
    id BLOB PRIMARY KEY
) STRICT;
