-- Respect a pause across employers at each of these shared hiring platforms.
CREATE OR REPLACE VIEW board_cooldowns AS
 SELECT blocked.source,max(blocked.retry_after)::timestamptz AS retry_after FROM (
 SELECT b.source,l.retry_after
 FROM crawl_boards l JOIN crawl_boards b ON b.provider=l.provider
 WHERE l.retry_after>now() AND (
  l.source=b.source OR
  l.provider IN ('greenhouse','lever','lever-eu','ashby','workable','smartrecruiters','gem','prospective','jobvite','yc','rippling','comeet','kula','manatal','deel','recruiterflow','paylocity','jobscore','join','screenloop','dover','polymer','lucca','pyjama','omnihr','moka','humi','employmenthero','trinethire','adp','inhire','needle') OR
  (l.provider='workday' AND split_part(l.slug,'.',2)=split_part(b.slug,'.',2))
 )
 UNION ALL
 SELECT b.source,c.yc_pause FROM crawl_boards b CROSS JOIN crawl_control c
 WHERE b.provider='yc' AND c.yc_pause>now()
 ) blocked GROUP BY blocked.source;

-- The old directory read Alignment's self-referencing link as a holding
-- in the fund itself. Remove that one assignment before seeding both firms.
-- The Greenhouse board and all of its postings keep their existing IDs.
DELETE FROM portfolio_companies WHERE company='generalatlantic.com'
 AND name='Alignment Healthcare' AND yc='' AND funds=ARRAY['generalatlantic'];
UPDATE portfolio_companies SET funds=array_remove(funds,'generalatlantic'),name='General Atlantic'
 WHERE company='generalatlantic.com' AND name='Alignment Healthcare'
 AND 'generalatlantic'=ANY(funds) AND cardinality(funds)>1;
