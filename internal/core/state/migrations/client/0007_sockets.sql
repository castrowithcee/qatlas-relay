-- For a target that is a Unix socket: the user who owns it, and whether the person confirmed one that gives practically
-- root. A TCP target has no owner.
ALTER TABLE shares ADD COLUMN owner INTEGER;
ALTER TABLE shares ADD COLUMN confirmed INTEGER NOT NULL DEFAULT 0;
