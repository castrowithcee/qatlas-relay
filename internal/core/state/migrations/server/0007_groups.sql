-- The person who runs the relay, as the operator says. Every member sees this person, who sees everybody.
ALTER TABLE server ADD COLUMN operator_member BLOB REFERENCES members (id) ON DELETE SET NULL;

-- The groups the operator sorts members into. No right hangs on one. With visible the persons in it see each other.
CREATE TABLE groups (
    id      BLOB PRIMARY KEY,
    name    TEXT NOT NULL UNIQUE,
    visible INTEGER NOT NULL DEFAULT 0 CHECK (visible IN (0, 1))
) STRICT;

CREATE TABLE group_members (
    grp    BLOB NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    member BLOB NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    PRIMARY KEY (grp, member)
) STRICT, WITHOUT ROWID;

CREATE INDEX group_members_member ON group_members (member);
