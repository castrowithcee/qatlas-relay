-- The services of this machine that others may be given the right to reach. The target never leaves the machine.
CREATE TABLE shares (
    name   TEXT PRIMARY KEY,
    target TEXT NOT NULL
) STRICT;
