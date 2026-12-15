-- The names of the services each machine shares, as it told them last. Only the machine knows what is behind a name.
CREATE TABLE services (
    machine BLOB NOT NULL REFERENCES machines (id) ON DELETE CASCADE,
    name    TEXT NOT NULL,
    PRIMARY KEY (machine, name)
) STRICT, WITHOUT ROWID;
