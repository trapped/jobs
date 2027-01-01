-- Polymer provides one rate-limited public API for every organization.
CREATE OR REPLACE VIEW board_cooldowns AS
 SELECT blocked.source,max(blocked.retry_after)::timestamptz AS retry_after FROM (
 SELECT b.source,l.retry_after
 FROM crawl_boards l JOIN crawl_boards b ON b.provider=l.provider
 WHERE l.retry_after>now() AND (
  l.source=b.source OR
  l.provider IN ('greenhouse','lever','lever-eu','ashby','workable','smartrecruiters','gem','prospective','jobvite','yc','rippling','comeet','kula','manatal','deel','recruiterflow','paylocity','jobscore','join','screenloop','dover','polymer','trinethire','adp','inhire','needle') OR
  (l.provider='workday' AND split_part(l.slug,'.',2)=split_part(b.slug,'.',2))
 )
 UNION ALL
 SELECT b.source,c.yc_pause FROM crawl_boards b CROSS JOIN crawl_control c
 WHERE b.provider='yc' AND c.yc_pause>now()
 ) blocked GROUP BY blocked.source;

-- Revisit feeds that the previous size or URL checks could not read.
-- A scheduler delay is distinct from a provider's Retry-After. Preserve
-- provider limits, leases, observed data, failures and scan cursors.
UPDATE crawl_boards
SET due=greatest(now(),checked+interval '1 hour',retry_after)
WHERE provider='greenhouse' AND alias_of IS NULL AND NOT nonproduction
 AND verified IS NULL AND checked IS NOT NULL AND failures>0 AND observed=0
 AND lease_until<=now() AND due>greatest(now(),checked+interval '1 hour',retry_after)
 AND (report LIKE 'Incomplete board.%' OR slug IN ('andurilindustries','spacex'));