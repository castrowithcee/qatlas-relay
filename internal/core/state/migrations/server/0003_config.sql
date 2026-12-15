-- How the server is reached moved to a file that only the administrator writes.
ALTER TABLE server DROP COLUMN relay;
ALTER TABLE server DROP COLUMN operator;
ALTER TABLE server DROP COLUMN listen;
ALTER TABLE server DROP COLUMN proxies;
