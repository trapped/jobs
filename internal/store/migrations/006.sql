-- Stop advertising old application pools as openings. Preserve the previous
-- listing, provider IDs, observations, saved notes and application history.
WITH inactive AS (
 UPDATE openings SET closed=true,rev=rev+1
 WHERE quality=3 AND NOT closed AND source NOT IN ('web','manual') AND (
   title_terms IN ('','job','jobs','job openings','open positions','open roles','available positions','careers',
                   'career opportunities','job not found','apply now','apply here','join our team','join the team')
   OR title_terms ~ '(^| )(talent (pools?|network|community|communities|pipeline|database|bank)|(general|open|spontaneous|speculative|unsolicited) applications?|general interest|expressions? of interest|future (roles|opportunities|positions|([a-z]+ )?openings)|register your interest|submit (your )?(resume|cv)|candidatura espontanea|candidature spontanee|initiativbewerbung|bolsa de empleo|candidatura libre)( |$)'
   OR title_terms ~ '^(introduce yourself|speculative cv|send (us )?your (resume|cv)|join (our |the )?talent)( |$)'
   OR (id IN (SELECT opening FROM postings WHERE source NOT IN ('web','manual')
      AND lower(url) ~ '^https://[^/]+(/(careers|jobs|open-positions|jobs/search)?/?)?$')
      AND lower(listing->>'url') ~ '^https://[^/]+(/(careers|jobs|open-positions|jobs/search)?/?)?$'))
 RETURNING id,rev,listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM inactive;

-- A first limited read can resume after the full server-requested pause.
-- Previous versions deferred a board with no results for an extra day.
UPDATE crawl_boards SET due=greatest(retry_after,checked+interval '1 hour')
 WHERE failures=1 AND retry_after IS NOT NULL AND checked IS NOT NULL
 AND due>greatest(retry_after,checked+interval '1 hour');
