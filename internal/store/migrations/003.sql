-- Separate queue wait from processing time. Keep a compact receipt for each
-- board check, including partial reads and optional unverified web leads.
ALTER TABLE runs ADD COLUMN dequeued timestamptz;
ALTER TABLE run_sources
 ADD COLUMN checked timestamptz,
 ADD COLUMN complete boolean NOT NULL DEFAULT false,
 ADD COLUMN observed integer NOT NULL DEFAULT 0,
 ADD COLUMN added integer NOT NULL DEFAULT 0,
 ADD COLUMN leads integer NOT NULL DEFAULT 0;
CREATE INDEX openings_by_source ON openings(source) WHERE NOT closed;
