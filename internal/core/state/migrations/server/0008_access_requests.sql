-- What asker wants asked to give to receiver. Nothing here is a right. A row without outcome is open until expires and
-- counts as expired after that, so time alone changes no row. It goes some time after its end, and with every person in it.
CREATE TABLE access_requests (
    id       BLOB PRIMARY KEY,
    asker    BLOB NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    asked    BLOB NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    receiver BLOB NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    service  TEXT NOT NULL,
    reason   TEXT NOT NULL,
    created  INTEGER NOT NULL,
    expires  INTEGER NOT NULL,
    -- 2 fulfilled, 3 declined, 4 withdrawn, as the protocol numbers them.
    outcome  INTEGER CHECK (outcome IN (2, 3, 4)),
    ended    INTEGER,
    CHECK ((outcome IS NULL) = (ended IS NULL))
) STRICT;

CREATE INDEX access_requests_asker ON access_requests (asker);
CREATE INDEX access_requests_asked ON access_requests (asked);
CREATE INDEX access_requests_receiver ON access_requests (receiver);
