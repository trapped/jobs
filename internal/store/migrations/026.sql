-- A recheck usually confirms the same job. Keep a database-owned digest
-- beside the row so it can be confirmed without loading a large document.
-- Existing rows pass through the normal comparison once, on their next
-- observation. No rewrite, description scan or table-wide reindex at boot.
-- One transaction can touch an entire large board. Leave room on the
-- same heap page for the next row version, so a clock update need not
-- re-index its description. This applies gradually as pages fill.
ALTER TABLE openings SET (fillfactor=46);
ALTER TABLE openings ADD COLUMN listing_digest bytea;
CREATE FUNCTION digest_listing() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 NEW.listing_digest := sha256(jsonb_send(NEW.listing));
 RETURN NEW;
END;
$$;
CREATE TRIGGER digest_listing BEFORE INSERT OR UPDATE OF listing ON openings
 FOR EACH ROW EXECUTE FUNCTION digest_listing();

-- The partial recheck index prevented HOT updates on every provider's
-- last_seen clock. Only the portal subset needs sorting, and the primary
-- key on (source, native_id) already bounds that scan.
DROP INDEX eures_recheck;

-- Never detoast the job description for clock-only or visibility changes.
CREATE OR REPLACE FUNCTION maintain_catalog_card() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND NEW.rev=OLD.rev AND NEW.source=OLD.source
   AND NEW.quality=OLD.quality AND NEW.title_terms=OLD.title_terms
   AND NEW.first_seen=OLD.first_seen AND NEW.listing_digest IS NOT NULL AND NEW.listing_digest=OLD.listing_digest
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

-- A shared board host can ask every tenant to pause.
CREATE OR REPLACE VIEW board_cooldowns AS
 SELECT blocked.source,max(blocked.retry_after)::timestamptz AS retry_after FROM (
 SELECT b.source,l.retry_after
 FROM crawl_boards l JOIN crawl_boards b ON b.provider=l.provider
 WHERE l.retry_after>now() AND (
  l.source=b.source OR
  l.provider IN ('greenhouse','lever','lever-eu','ashby','workable','smartrecruiters','gem','prospective','jobvite','yc','rippling','comeet','kula','manatal','deel','recruiterflow','paylocity','jobscore','join','screenloop','dover','trinethire','adp','inhire','needle') OR
  (l.provider='workday' AND split_part(l.slug,'.',2)=split_part(b.slug,'.',2))
 )
 UNION ALL
 SELECT b.source,c.yc_pause FROM crawl_boards b CROSS JOIN crawl_control c
 WHERE b.provider='yc' AND c.yc_pause>now()
 ) blocked GROUP BY blocked.source;
