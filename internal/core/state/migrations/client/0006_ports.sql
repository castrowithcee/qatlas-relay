-- The ports of this machine that lead to a service of another one. user_id is the user who opened the port. The codes
-- say where it leads; person and machine are the names they had then.
CREATE TABLE ports (
    port         INTEGER PRIMARY KEY,
    user_id      TEXT NOT NULL,
    service      TEXT NOT NULL,
    person_code  TEXT NOT NULL,
    machine_code TEXT NOT NULL,
    person       TEXT NOT NULL,
    machine      TEXT NOT NULL
) STRICT;
