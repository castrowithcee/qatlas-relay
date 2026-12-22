-- Whether the server keeps a history of connections, and for how many days.
ALTER TABLE server ADD COLUMN history INTEGER NOT NULL DEFAULT 0 CHECK (history IN (0, 1));
ALTER TABLE server ADD COLUMN history_days INTEGER NOT NULL DEFAULT 30;

-- Ended connections. IDs and names are copies without foreign keys, so an entry outlives a removed member. Times are
-- seconds since 1970 in UTC.
CREATE TABLE history (
    from_person       BLOB NOT NULL,
    from_person_name  TEXT NOT NULL,
    from_machine      BLOB NOT NULL,
    from_machine_name TEXT NOT NULL,
    to_person         BLOB NOT NULL,
    to_person_name    TEXT NOT NULL,
    to_machine        BLOB NOT NULL,
    to_machine_name   TEXT NOT NULL,
    service           TEXT NOT NULL,
    started           INTEGER NOT NULL,
    ended             INTEGER NOT NULL,
    sent              INTEGER NOT NULL,
    received          INTEGER NOT NULL
) STRICT;

CREATE INDEX history_ended ON history (ended);
