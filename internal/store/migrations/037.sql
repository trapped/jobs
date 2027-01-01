-- The same lock, expiry and invalidation protect the whole board and its
-- per-employer breakdown. NULL means the breakdown hasn't been calculated.
-- A title or employer edit can move a role even if its folded title is unchanged.
ALTER TABLE catalog_totals ADD COLUMN employers jsonb;

CREATE OR REPLACE FUNCTION invalidate_total() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND NEW.source=OLD.source AND NEW.quality=OLD.quality
  AND NEW.closed=OLD.closed AND NEW.unlisted=OLD.unlisted
  AND NEW.title_terms=OLD.title_terms AND NEW.expires IS NOT DISTINCT FROM OLD.expires
  AND NEW.last_seen=OLD.last_seen AND NEW.company=OLD.company AND NEW.title=OLD.title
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
