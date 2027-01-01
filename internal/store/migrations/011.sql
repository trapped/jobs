-- Avoid decompressing an entire job to search its company or location.
-- Leave older rows readable and backfill them in small batches. A table
-- rewrite at startup can exceed the migration budget on a busy server.
ALTER TABLE openings ADD COLUMN company_text text, ADD COLUMN location_text text;
CREATE INDEX pending_fields ON openings(id) WHERE company_text IS NULL AND source<>'web';

CREATE OR REPLACE VIEW catalog_openings AS
 SELECT id,rev,listing,quality,first_seen,last_seen,source,closed,title_terms,match_terms,
  (quality=3 AND NOT closed AND last_seen>=now()-interval '14 days'
   AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs')) AS available,
  company_text,location_text
 FROM openings WHERE source<>'web' AND quality>=2;
