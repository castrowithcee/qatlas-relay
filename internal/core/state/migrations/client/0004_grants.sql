-- The person this machine belongs to, once that is proven. The server cannot name another one later.
ALTER TABLE relay ADD COLUMN member BLOB;

-- The rights that this machine gave, as it signed them. Nobody else is let in, whatever the server says.
CREATE TABLE grants (
    id        BLOB PRIMARY KEY,
    service   TEXT NOT NULL,
    member    BLOB NOT NULL,
    body      BLOB NOT NULL,
    signature BLOB NOT NULL
) STRICT;

-- The persons and machines this machine gave a right or compared the code of. They stay for good, so a known name
-- with another key stands out. member is the person, for a person itself the same as id.
CREATE TABLE contacts (
    id       BLOB PRIMARY KEY,
    member   BLOB NOT NULL,
    compared INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Every name a contact ever had, the latest with the highest rowid.
CREATE TABLE contact_names (
    contact BLOB NOT NULL REFERENCES contacts (id) ON DELETE CASCADE,
    name    TEXT NOT NULL,
    UNIQUE (contact, name)
) STRICT;
