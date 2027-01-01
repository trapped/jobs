-- Some brands publish inside their parent's hiring system. The board
-- retains one cursor, one set of posting IDs and one observation history.
-- An employer restriction is a property of the portfolio link only.
ALTER TABLE portfolio_boards ADD COLUMN employer text NOT NULL DEFAULT '';

-- The provider APIs below share capacity across employers.
CREATE OR REPLACE VIEW board_cooldowns AS
 SELECT blocked.source,max(blocked.retry_after)::timestamptz AS retry_after FROM (
 SELECT b.source,l.retry_after
 FROM crawl_boards l JOIN crawl_boards b ON b.provider=l.provider
 WHERE l.retry_after>now() AND (
  l.source=b.source OR
  l.provider IN ('greenhouse','lever','lever-eu','ashby','workable','smartrecruiters','gem','prospective','jobvite','yc','rippling','comeet','kula','manatal','deel','recruiterflow','paylocity','jobscore','join','screenloop','dover','polymer','lucca','pyjama','employmenthero','trinethire','adp','inhire','needle') OR
  (l.provider='workday' AND split_part(l.slug,'.',2)=split_part(b.slug,'.',2))
 )
 UNION ALL
 SELECT b.source,c.yc_pause FROM crawl_boards b CROSS JOIN crawl_control c
 WHERE b.provider='yc' AND c.yc_pause>now()
 ) blocked GROUP BY blocked.source;

-- Humi's YC website points to its acquirer. Keep all direct investors
-- and only transfer the YC identity. The registry links its own postings.
INSERT INTO portfolio_companies(company,name,domain,funds,yc)
SELECT 'humi.ca','Humi','humi.ca',ARRAY['yc'],'humi'
FROM portfolio_companies WHERE company='employmenthero.com' AND yc='humi'
ON CONFLICT DO NOTHING;
DELETE FROM portfolio_boards WHERE company='employmenthero.com' AND source='yc:humi';
UPDATE portfolio_companies SET funds=array_remove(funds,'yc'),yc=''
WHERE company='employmenthero.com' AND yc='humi' AND cardinality(funds)>1;
DELETE FROM portfolio_companies WHERE company='employmenthero.com' AND yc='humi' AND funds=ARRAY['yc'];

-- Pick up brand labels on the next eligible read without skipping an
-- in-flight page, an active lease, or a provider cooldown.
UPDATE crawl_boards
SET due=greatest(now(),checked+interval '1 hour',retry_after)
WHERE source IN ('greenhouse:spacex','tech:google','smartrecruiters:deliveryhero')
 AND alias_of IS NULL AND NOT nonproduction AND checked IS NOT NULL
 AND lease_until<=now() AND due>greatest(now(),checked+interval '1 hour',retry_after);
