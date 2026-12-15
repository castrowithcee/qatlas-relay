-- Who this server is and where it listens.
CREATE TABLE server (
    id       INTEGER PRIMARY KEY CHECK (id = 1),
    key      BLOB NOT NULL,
    relay    TEXT NOT NULL,
    operator TEXT NOT NULL,
    listen   TEXT NOT NULL,
    -- Networks of the reverse proxy whose X-Forwarded-For counts, separated by spaces.
    proxies  TEXT NOT NULL
) STRICT;

-- id is the hash of root, the key of the person's first machine.
CREATE TABLE members (
    id   BLOB PRIMARY KEY,
    root BLOB NOT NULL UNIQUE,
    name TEXT NOT NULL
) STRICT;

-- The admitted keys. id is the hash of key.
CREATE TABLE machines (
    id     BLOB PRIMARY KEY,
    key    BLOB NOT NULL UNIQUE,
    member BLOB NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    name   TEXT NOT NULL
) STRICT;

CREATE INDEX machines_member ON machines (member);
