-- The rights to reach a service, each as its machine signed it. Only owner can make one; the server passes it on.
-- ended says who took a right away, 'owner' or 'operator'. Such a row stays, so the same right never comes back.
CREATE TABLE grants (
    id        BLOB PRIMARY KEY,
    owner     BLOB NOT NULL REFERENCES machines (id) ON DELETE CASCADE,
    service   TEXT NOT NULL,
    member    BLOB NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    -- NULL for all machines of member.
    machine   BLOB REFERENCES machines (id) ON DELETE CASCADE,
    body      BLOB NOT NULL,
    signature BLOB NOT NULL,
    created   INTEGER NOT NULL,
    ended     TEXT CHECK (ended IN ('owner', 'operator'))
) STRICT;

CREATE INDEX grants_owner ON grants (owner);
CREATE INDEX grants_member ON grants (member);
CREATE INDEX grants_machine ON grants (machine);
