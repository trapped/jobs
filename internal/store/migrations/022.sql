-- Narrow comparison to public EURES descriptions. This expression
-- selects candidates only. The reader always compares the full text.
CREATE INDEX eures_description ON openings (md5(listing->>'description'))
 WHERE NOT closed AND source='eures:portal';
