-- One row that ties the file to its role. The format version is the newest row of schema_migrations.
CREATE TABLE metadata (
    id   INTEGER PRIMARY KEY CHECK (id = 1),
    role TEXT NOT NULL CHECK (role = 'server')
) STRICT;

INSERT INTO metadata (id, role) VALUES (1, 'server');
