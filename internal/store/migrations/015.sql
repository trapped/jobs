-- Keep a first omission separate from a confirmed closure. Previous
-- revisions stay visible in the shortlist, pipeline and history.
ALTER TABLE openings ADD COLUMN unlisted boolean NOT NULL DEFAULT false;
UPDATE openings o SET unlisted=true WHERE o.quality=3 AND NOT o.closed
 AND (o.id,o.source) IN (SELECT p.opening,p.source FROM postings p WHERE p.missing=1)
 AND NOT EXISTS (SELECT 1 FROM postings p WHERE p.opening=o.id AND p.source=o.source AND p.missing=0);

CREATE OR REPLACE VIEW catalog_openings AS
 SELECT id,rev,listing,quality,first_seen,last_seen,source,closed,title_terms,match_terms,
  (quality=3 AND NOT closed AND NOT unlisted AND last_seen>=now()-interval '14 days'
   AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs')) AS available,
  company_text,location_text
 FROM openings WHERE source<>'web' AND quality>=2;

DROP INDEX visible_by_arrival;
CREATE INDEX visible_by_arrival ON openings(first_seen DESC,id) INCLUDE (last_seen)
 WHERE quality=3 AND NOT closed AND NOT unlisted AND source<>'web'
 AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs');
