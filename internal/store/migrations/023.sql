-- Big tech and YC need independent budgets for individual detail pages.
-- PostgreSQL cannot use a newly added enum value in the transaction which
-- added it. Replace the three-row enum atomically and preserve old leases.
ALTER TYPE crawl_kind RENAME TO previous_crawl_kind;
CREATE TYPE crawl_kind AS ENUM ('catalog','paged','workday','tech','yc');
ALTER TABLE crawl_lanes ALTER COLUMN lane TYPE crawl_kind USING lane::text::crawl_kind;
DROP TYPE previous_crawl_kind;
INSERT INTO crawl_lanes(lane) VALUES ('tech'),('yc');

ALTER TABLE crawl_control ADD COLUMN yc_due timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN yc_pause timestamptz;
-- A 429 from YC pauses other YC boards too. Technology boards have
-- independent public hosts, so each uses its own cooldown.
CREATE OR REPLACE VIEW board_cooldowns AS
 SELECT blocked.source,max(blocked.retry_after)::timestamptz AS retry_after FROM (
 SELECT b.source,l.retry_after
 FROM crawl_boards l JOIN crawl_boards b ON b.provider=l.provider
 WHERE l.retry_after>now() AND (
  l.source=b.source OR
  l.provider IN ('greenhouse','lever','lever-eu','ashby','workable','smartrecruiters','gem','prospective','jobvite','yc','rippling','comeet','kula','manatal','deel','recruiterflow','paylocity') OR
  (l.provider='workday' AND split_part(l.slug,'.',2)=split_part(b.slug,'.',2))
 )
 UNION ALL
 SELECT b.source,c.yc_pause FROM crawl_boards b CROSS JOIN crawl_control c
 WHERE b.provider='yc' AND c.yc_pause>now()
 ) blocked GROUP BY blocked.source;
