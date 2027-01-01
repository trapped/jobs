-- Restrict model research on two shared boards to explicit title evidence.
-- The employer still comes directly from the posting.
CREATE OR REPLACE FUNCTION portfolio_employer(board text, company text, title text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
 SELECT CASE
  WHEN board='tech:kakao' AND company='Kakao'
   AND title ~ '(^|[^[:alnum:]])(LLM|Foundation Model|생성형 모델) Research Engineer([^[:alnum:]]|$)'
   THEN 'Kakao model research'
  WHEN board='tech:sk' AND company='SK telecom' AND title ~ '\mA\.X\M'
   THEN 'SK Telecom A.X'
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
