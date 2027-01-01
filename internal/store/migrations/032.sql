-- A parent board can advertise research roles for several labs. This
-- projection is used only for directory membership. It never rewrites the
-- employer, title, source or identity of an existing vacancy. Require an
-- explicit team name in the ATS title on the corresponding parent board.
CREATE FUNCTION portfolio_employer(board text, company text, title text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
 SELECT CASE
  WHEN board='tech:meta' AND company='Meta' THEN
   CASE WHEN title ~ '\m(Meta Superintelligence Labs?|MSL)\M' THEN 'Meta Superintelligence Labs'
        WHEN title ~ '\mFAIR\M' AND title ~ '\m(Research|Scientist|Engineer|AI|Learning|Foundations)\M'
         AND title !~* '\m(career|job|recruitment|university) fair\M' THEN 'Meta FAIR'
        ELSE company END
  WHEN board='tech:amazon' THEN
   CASE WHEN title ~ '\mFrontier AI (?:& |and )?Robotics\M' THEN 'Amazon Frontier AI & Robotics'
        WHEN title ~ '\m(AGI|Artificial General Intelligence|Amazon Nova)\M' THEN 'Amazon AGI'
        ELSE company END
  WHEN board='tech:apple' AND title ~ '\mApple Foundation Models?\M' THEN 'Apple Foundation Models'
  WHEN board='tech:bytedance' AND title ~ '\mSeed[ -](Model|Audio|AI for Science)\M'
   THEN 'ByteDance Seed'
  WHEN board='tech:google' AND company='Google' AND title ~ '\mGoogle Research\M' THEN 'Google Research'
  WHEN board='tech:nvidia' THEN
   CASE WHEN title ~ '\mNVIDIA Research\M' THEN 'NVIDIA Research'
        WHEN title ~ '\mNemotron\M' THEN 'NVIDIA Nemotron'
        ELSE company END
  WHEN board='tech:microsoft' AND title ~ '\mMicrosoft Research\M' THEN 'Microsoft Research'
  WHEN board='greenhouse:databricks' AND title ~ '\m(MosaicML|Mosaic AI)\M' THEN 'Databricks Mosaic AI'
  WHEN board='ashby:snowflake' AND title ~ '\mSnowflake AI Research\M' THEN 'Snowflake AI Research'
  ELSE company END
$$;

-- Keep Cider's original source ID. Its browser reader shares the Feishu budget.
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
 SELECT b.source,l.retry_after
 FROM crawl_boards l CROSS JOIN crawl_boards b
 WHERE l.retry_after>now() AND (l.provider='feishu' OR l.source='tech:cider')
 AND (b.provider='feishu' OR b.source='tech:cider')
 UNION ALL
 SELECT b.source,c.yc_pause FROM crawl_boards b CROSS JOIN crawl_control c
 WHERE b.provider='yc' AND c.yc_pause>now()
 ) blocked GROUP BY blocked.source;
