-- Advance a paginated board one page per visit. Keep native IDs and the
-- first transaction time until a full, distinct inventory is established.
ALTER TABLE crawl_boards
 ADD COLUMN scan_started timestamptz,
 ADD COLUMN scan_total integer NOT NULL DEFAULT 0,
 ADD COLUMN scan_ids text[];

-- A source's last application day remains valid throughout the UTC day.
-- Filter it on every read even if the worker has been offline.
ALTER TABLE openings ADD COLUMN expires date;
CREATE INDEX expiring_openings ON openings(expires) WHERE NOT closed AND expires IS NOT NULL;
CREATE OR REPLACE VIEW catalog_openings AS
 SELECT id,rev,listing,quality,first_seen,last_seen,source,closed,title_terms,match_terms,
  (quality=3 AND NOT closed AND NOT unlisted AND last_seen>=now()-interval '14 days'
   AND (expires IS NULL OR expires >= (now() AT TIME ZONE 'UTC')::date)
   AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs')) AS available,
  company_text,location_text
 FROM openings WHERE source<>'web' AND quality>=2;

DROP INDEX visible_by_arrival;
CREATE INDEX visible_by_arrival ON openings(first_seen DESC,id) INCLUDE (last_seen,expires)
 WHERE quality=3 AND NOT closed AND NOT unlisted AND source<>'web'
 AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs');
