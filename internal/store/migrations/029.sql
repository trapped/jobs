-- A cold visit to the catalog should read a page of postings and one
-- counter per source, even while PostgreSQL is sharing a busy disk.
-- Keep last_seen on the card heap, free of a constantly changing index.
CREATE VIEW current_cards AS
 SELECT id,source,first_seen,title_terms,title,company,location,areas,
        least(last_seen+interval '14 days', (expires+1)::timestamp AT TIME ZONE 'UTC')::timestamptz AS valid_until
 FROM catalog_cards
 WHERE source<>'web' AND quality=3 AND NOT closed AND NOT unlisted
  AND last_seen>=now()-interval '14 days'
  AND (expires IS NULL OR expires >= (now() AT TIME ZONE 'UTC')::date)
  AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs');

-- Retain the original backfill fallback. Reading current_cards directly
-- after backfill lets the planner use the arrival index with LIMIT.
CREATE OR REPLACE VIEW live_catalog AS
 SELECT id,source,first_seen,title_terms,title,company,location,areas
 FROM current_cards WHERE (SELECT ready FROM catalog_build)
 UNION ALL
 SELECT id,source,first_seen,title_terms,coalesce(listing->>'title',''),coalesce(company_text,listing->>'company',''),
  coalesce(listing->>'location',''),coalesce(listing->>'areas','')
 FROM catalog_openings WHERE NOT (SELECT ready FROM catalog_build) AND available;

ALTER TABLE catalog_build ADD COLUMN counted boolean NOT NULL DEFAULT false;
CREATE TABLE catalog_totals(
 source text PRIMARY KEY, visible integer NOT NULL DEFAULT 0,
 valid_until timestamptz NOT NULL DEFAULT '-infinity'
);

-- The first mutation dirties the source in the same transaction. The
-- upsert also locks an already dirty row, serializing it with a recount.
CREATE FUNCTION invalidate_total() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND NEW.source=OLD.source AND NEW.quality=OLD.quality
  AND NEW.closed=OLD.closed AND NEW.unlisted=OLD.unlisted
  AND NEW.title_terms=OLD.title_terms AND NEW.expires IS NOT DISTINCT FROM OLD.expires
  AND NEW.last_seen=OLD.last_seen
 THEN RETURN NULL; END IF;
 IF TG_OP='DELETE' OR (TG_OP='UPDATE' AND OLD.source<>NEW.source) THEN
  INSERT INTO catalog_totals(source) VALUES(OLD.source)
  ON CONFLICT(source) DO UPDATE SET valid_until='-infinity'
   WHERE catalog_totals.valid_until<>'-infinity';
 END IF;
 IF TG_OP<>'DELETE' THEN
  INSERT INTO catalog_totals(source) VALUES(NEW.source)
  ON CONFLICT(source) DO UPDATE SET valid_until='-infinity'
   WHERE catalog_totals.valid_until<>'-infinity';
 END IF;
 RETURN NULL;
END;
$$;
CREATE TRIGGER invalidate_card_total AFTER INSERT OR UPDATE OR DELETE ON catalog_cards
 FOR EACH ROW EXECUTE FUNCTION invalidate_total();
