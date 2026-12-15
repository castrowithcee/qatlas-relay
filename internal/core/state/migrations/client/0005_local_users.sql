-- The users of this machine who may connect through a client that runs as a service of the system, each for a single
-- right that this machine has. user_id is the numeric ID of the user, not the name.
CREATE TABLE local_users (
    grant_id BLOB NOT NULL,
    user_id  TEXT NOT NULL,
    PRIMARY KEY (grant_id, user_id)
) STRICT;
