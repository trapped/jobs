-- YC's 1000Memories profile points to Ancestry after the acquisition.
-- Preserve the YC profile without assigning it Ancestry's board.
INSERT INTO portfolio_companies(company,name,domain,funds,yc)
SELECT '@yc:1000memories','1000Memories','',ARRAY['yc'],'1000memories'
FROM portfolio_companies WHERE company='ancestry.com' AND yc='1000memories'
ON CONFLICT DO NOTHING;
DELETE FROM portfolio_boards WHERE company='ancestry.com' AND source='yc:1000memories';
DELETE FROM portfolio_companies WHERE company='ancestry.com'
 AND yc='1000memories' AND funds=ARRAY['yc'];
UPDATE portfolio_companies SET funds=array_remove(funds,'yc'),yc=''
WHERE company='ancestry.com' AND yc='1000memories' AND cardinality(funds)>1;
