-- The key of this machine; it never leaves it.
CREATE TABLE machine (
    id  INTEGER PRIMARY KEY CHECK (id = 1),
    key BLOB NOT NULL
) STRICT;

-- The relay this machine belongs to.
CREATE TABLE relay (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    address    TEXT NOT NULL,
    server_key BLOB NOT NULL
) STRICT;
