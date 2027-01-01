-- Report the same earliest allowed request to the scheduler, explicit
-- watchlists and the board catalog. Workday limits apply to a shard.
-- A custom careers host never blocks an unrelated host.
CREATE VIEW board_cooldowns AS
 SELECT b.source,max(l.retry_after)::timestamptz AS retry_after
 FROM crawl_boards l JOIN crawl_boards b ON b.provider=l.provider
 WHERE l.retry_after>now() AND (
  l.source=b.source OR
  l.provider IN ('greenhouse','lever','lever-eu','ashby','workable','smartrecruiters','gem','prospective','jobvite') OR
  (l.provider='workday' AND split_part(l.slug,'.',2)=split_part(b.slug,'.',2))
 )
 GROUP BY b.source;
