-- Provider job identity already folds the company token on these services.
-- Keep earlier observations, but only schedule one spelling of the board.
-- An operator-selected spelling always wins and is never retired.
ALTER TABLE crawl_boards ADD COLUMN alias_of text REFERENCES crawl_boards(source);
WITH preferred AS (
 SELECT source,first_value(source) OVER (
   PARTITION BY lower(source)
   ORDER BY (origin='selected') DESC,(verified IS NOT NULL) DESC,created,source
 ) AS canonical
 FROM crawl_boards
 WHERE provider IN ('greenhouse','ashby','lever','lever-eu','smartrecruiters','gem','workable')
)
UPDATE crawl_boards b SET alias_of=p.canonical
FROM preferred p WHERE b.source=p.source AND b.source<>p.canonical AND b.origin<>'selected';

WITH aliases AS (
 SELECT alias_of,max(discovered) AS discovered,max(retry_after) AS pause
 FROM crawl_boards WHERE alias_of IS NOT NULL GROUP BY alias_of
)
UPDATE crawl_boards b SET discovered=greatest(b.discovered,a.discovered),
 retry_after=greatest(b.retry_after,a.pause),due=greatest(b.due,a.pause)
FROM aliases a WHERE a.alias_of=b.source;

-- Only move a job back to the preferred board if both reported the same
-- opening. All native IDs and old URLs remain available as history.
UPDATE openings o SET source=b.alias_of FROM crawl_boards b
WHERE b.source=o.source AND b.alias_of IS NOT NULL
AND EXISTS (SELECT 1 FROM postings p WHERE p.opening=o.id AND p.source=b.alias_of);

CREATE INDEX active_board_tokens ON crawl_boards(lower(source)) WHERE alias_of IS NULL;
