-- Public boards also advertise unsolicited applications in Dutch and German.
WITH inactive AS (
 UPDATE openings SET closed=true,rev=rev+1
 WHERE quality=3 AND NOT closed AND source NOT IN ('web','manual') AND
  title_terms ~ '(^| )(general resume submission|(open|spontane) sollicitatie|talentpool|bewerberpool)( |$)'
 RETURNING id,rev,listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM inactive;
