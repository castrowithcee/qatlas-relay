-- The limits of each member, 0 being none. The server holds what applies to everybody, a member only where it differs:
-- NULL follows the server.
ALTER TABLE server ADD COLUMN speed_limit INTEGER NOT NULL DEFAULT 0 CHECK (speed_limit >= 0);
ALTER TABLE server ADD COLUMN connection_limit INTEGER NOT NULL DEFAULT 0 CHECK (connection_limit >= 0);
ALTER TABLE members ADD COLUMN speed_limit INTEGER CHECK (speed_limit >= 0);
ALTER TABLE members ADD COLUMN connection_limit INTEGER CHECK (connection_limit >= 0);
