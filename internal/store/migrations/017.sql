-- Platsbanken is a source of employer board handles. Keep evidence
-- on existing boards too, independently of watchlist membership.
ALTER TABLE crawl_boards ADD COLUMN platsbanken timestamptz;
ALTER TABLE crawl_control
 ADD COLUMN platsbanken_due timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN platsbanken_before text NOT NULL DEFAULT '',
 ADD COLUMN platsbanken_offset integer NOT NULL DEFAULT 0 CHECK(platsbanken_offset BETWEEN 0 AND 2000),
 ADD COLUMN platsbanken_checked timestamptz,
 ADD COLUMN platsbanken_failed boolean NOT NULL DEFAULT false;
