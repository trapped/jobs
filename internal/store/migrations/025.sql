-- Keep the hot search fields separate from the large job document and its
-- full-text index. A successful recheck of an unchanged ad updates a clock.
-- Indexing that clock on openings forced every description back through GIN.
DROP INDEX by_recency;
DROP INDEX visible_by_arrival;
ALTER TABLE openings SET (fillfactor=78);
ALTER TABLE postings SET (fillfactor=82);

CREATE TABLE catalog_cards(
 id text PRIMARY KEY REFERENCES openings(id) ON DELETE CASCADE,
 source text NOT NULL, quality integer NOT NULL,
 first_seen timestamptz NOT NULL, last_seen timestamptz NOT NULL, expires date,
 closed boolean NOT NULL, unlisted boolean NOT NULL,
 title text NOT NULL, title_terms text NOT NULL, company text NOT NULL,
 location text NOT NULL, areas text NOT NULL
) WITH (fillfactor=80);
CREATE INDEX cards_arrivals ON catalog_cards(first_seen DESC,id);
CREATE INDEX cards_board ON catalog_cards(source);
CREATE TABLE catalog_build(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 after_id text NOT NULL DEFAULT '', ready boolean NOT NULL
);
INSERT INTO catalog_build(ready) SELECT NOT EXISTS(SELECT FROM openings);

-- Keep a record even for hidden jobs. A concurrent closure wins over an
-- older backfill row via ON CONFLICT DO NOTHING. Never expose a partial copy.
CREATE FUNCTION maintain_catalog_card() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND NEW.rev=OLD.rev AND NEW.source=OLD.source
   AND NEW.quality=OLD.quality AND NEW.title_terms=OLD.title_terms
   AND NEW.first_seen=OLD.first_seen AND NEW.listing IS NOT DISTINCT FROM OLD.listing
 THEN
  UPDATE catalog_cards SET last_seen=NEW.last_seen,expires=NEW.expires,
     closed=NEW.closed,unlisted=NEW.unlisted WHERE id=NEW.id;
  IF FOUND THEN RETURN NULL; END IF;
 END IF;
 INSERT INTO catalog_cards(id,source,quality,first_seen,last_seen,expires,closed,unlisted,title,title_terms,company,location,areas)
 VALUES(NEW.id,NEW.source,NEW.quality,NEW.first_seen,NEW.last_seen,NEW.expires,NEW.closed,NEW.unlisted,
   coalesce(NEW.listing->>'title',''),NEW.title_terms,coalesce(NEW.listing->>'company',''),
   coalesce(NEW.listing->>'location',''),coalesce(NEW.listing->>'areas',''))
 ON CONFLICT(id) DO UPDATE SET source=excluded.source,quality=excluded.quality,first_seen=excluded.first_seen,
  last_seen=excluded.last_seen,expires=excluded.expires,closed=excluded.closed,unlisted=excluded.unlisted,
  title=excluded.title,title_terms=excluded.title_terms,company=excluded.company,location=excluded.location,areas=excluded.areas;
 RETURN NULL;
END;
$$;
CREATE TRIGGER project_catalog AFTER INSERT OR UPDATE ON openings
 FOR EACH ROW EXECUTE FUNCTION maintain_catalog_card();

-- The two branches are mutually exclusive within the reader's snapshot.
-- Use the original view until the last batch commits. Both use the same
-- 14-day freshness window and inclusive final application date.
CREATE VIEW live_catalog AS
 SELECT id,source,first_seen,title_terms,title,company,location,areas FROM catalog_cards
 WHERE (SELECT ready FROM catalog_build)
  AND source<>'web' AND quality=3 AND NOT closed AND NOT unlisted
  AND last_seen>=now()-interval '14 days'
  AND (expires IS NULL OR expires >= (now() AT TIME ZONE 'UTC')::date)
  AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs')
 UNION ALL
 SELECT id,source,first_seen,title_terms,coalesce(listing->>'title',''),coalesce(company_text,listing->>'company',''),
  coalesce(listing->>'location',''),coalesce(listing->>'areas','')
 FROM catalog_openings WHERE NOT (SELECT ready FROM catalog_build) AND available;
