-- A public ATS endpoint can be a demonstration environment. Keep the
-- board and every previous revision for audit and application history.
-- This predicate matches the provider-specific handles in ValidBoard.
ALTER TABLE crawl_boards ADD COLUMN nonproduction boolean GENERATED ALWAYS AS
 (source ~* '^(smartrecruiters:clientdemosandbox[0-9]*|lever(-eu)?:leverdemo|greenhouse:(edobest|ekoexcel|examplecorp|newglobe|sei)sandbox)$') STORED NOT NULL;

WITH retired AS (
 UPDATE openings SET closed=true,rev=rev+1
 WHERE NOT closed AND quality=3 AND source IN (SELECT source FROM crawl_boards WHERE nonproduction)
 RETURNING id,rev,listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM retired;
