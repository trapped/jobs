-- Cantina's video and AI positions belong to cantina.com. The security
-- company formerly known as Spearbit uses a different recruiting system.
-- Update the directory label and let the next verified import create
-- revisions for the corresponding postings through the normal write path.
UPDATE crawl_boards SET name='Cantina',due=least(due,now())
 WHERE source='ashby:cantina' AND name='Cantina (Spearbit)' AND origin<>'selected';

-- Preserve the existing team rules for shared parent boards.
CREATE OR REPLACE FUNCTION portfolio_employer(board text, company text, title text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
 SELECT CASE
  WHEN board='tech:tencent' AND company='Tencent' AND (title ~* '\mHunyuan\M' OR title LIKE '%混元%')
    THEN 'Tencent Hunyuan'
  WHEN board='tech:navercloud' AND company='NAVER CLOUD'
   AND (title ~* '\mHyperCLOVA( ?X)?\M' OR title LIKE '%하이퍼클로바%') THEN 'NAVER HyperCLOVA X'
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

-- Respect shared platform cooldowns across employer indexes and detail reads.
CREATE OR REPLACE VIEW board_cooldowns AS
 SELECT blocked.source,max(blocked.retry_after)::timestamptz AS retry_after FROM (
 SELECT b.source,l.retry_after
 FROM crawl_boards l JOIN crawl_boards b ON b.provider=l.provider
 WHERE l.retry_after>now() AND (
  l.source=b.source OR
  l.provider IN ('greenhouse','lever','lever-eu','ashby','workable','smartrecruiters','gem','prospective','jobvite','yc','rippling','comeet','kula','manatal','deel','recruiterflow','paylocity','jobscore','join','screenloop','dover','polymer','lucca','pyjama','omnihr','moka','talentio','greeting','werecruit','humi','employmenthero','trinethire','adp','inhire','needle') OR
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
