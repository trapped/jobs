-- A registry is independent of searches and candidates. A hit from a search
-- engine is only a possible board address. It carries no listing evidence.
CREATE TABLE crawl_boards (
 source text PRIMARY KEY, provider text NOT NULL, slug text NOT NULL,
 name text NOT NULL DEFAULT '', origin text NOT NULL CHECK(origin IN ('directory','discovery','selected')),
 created timestamptz NOT NULL DEFAULT now(), discovered timestamptz,
 verified timestamptz, checked timestamptz, complete boolean NOT NULL DEFAULT false,
 observed integer NOT NULL DEFAULT 0, added integer NOT NULL DEFAULT 0,
 failures integer NOT NULL DEFAULT 0, report text NOT NULL DEFAULT '',
 due timestamptz NOT NULL DEFAULT now(), retry_after timestamptz, next_offset integer NOT NULL DEFAULT 0,
 lease text NOT NULL DEFAULT '', lease_until timestamptz NOT NULL DEFAULT '-infinity',
 UNIQUE(provider,slug), CHECK(source=provider||':'||slug)
);
CREATE INDEX crawl_limits ON crawl_boards(provider,retry_after) WHERE retry_after IS NOT NULL;
CREATE INDEX crawl_due ON crawl_boards(due);
CREATE INDEX crawl_provider ON crawl_boards(provider,verified);
CREATE TABLE crawl_lanes(
 paged boolean PRIMARY KEY, lease text NOT NULL DEFAULT '', lease_until timestamptz NOT NULL DEFAULT '-infinity'
);
INSERT INTO crawl_lanes(paged) VALUES(false),(true);

CREATE TABLE crawl_control(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton), sequence_no bigint NOT NULL DEFAULT 0,
 next_discovery timestamptz NOT NULL DEFAULT now(), last_discovery timestamptz,
 last_hits integer NOT NULL DEFAULT 0, last_added integer NOT NULL DEFAULT 0,
 last_report text NOT NULL DEFAULT ''
);
INSERT INTO crawl_control DEFAULT VALUES;

-- Reuse the latest real board checks on upgrade, including cooldowns and
-- cursors. Do not retry an entire watchlist just because the process restarted.
INSERT INTO crawl_boards(source,provider,slug,name,origin,verified,checked,complete,observed,added,report,due,retry_after,next_offset)
SELECT DISTINCT ON (rs.source) rs.source,b->>'provider',b->>'slug',coalesce(b->>'name',''),'selected',
 CASE WHEN rs.observed>0 OR rs.complete THEN rs.checked END,rs.checked,rs.complete,rs.observed,rs.added,rs.report,
 greatest(rs.checked+interval '1 day',rs.retry_after),rs.retry_after,rs.next_offset
FROM run_sources rs JOIN runs r ON r.id=rs.run_id JOIN searches s ON s.id=r.search_id
CROSS JOIN LATERAL jsonb_array_elements(nullif(s.criteria->'boards','null'::jsonb)) b
WHERE rs.checked IS NOT NULL AND rs.source<>'web' AND rs.source=(b->>'provider')||':'||(b->>'slug')
ORDER BY rs.source,rs.checked DESC;

-- Keep historical receipts in place. A previous snippet can be upgraded
-- when the actual provider reports the URL, but it can never be served.
ALTER TABLE openings ADD CONSTRAINT no_new_excerpts
 CHECK ((source='manual' AND quality=2) OR (source NOT IN ('web','manual') AND quality=3)) NOT VALID;
-- Keep older manual records and application history accessible separately.
-- Provider checks also reject evergreen forms when reading new snapshots.
CREATE VIEW catalog_openings AS
 SELECT o.*, (quality=3 AND NOT closed AND last_seen>=now()-interval '14 days'
   AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs')) AS available
 FROM openings o WHERE source<>'web' AND quality>=2;
