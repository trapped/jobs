-- name: Profiles :many
SELECT id,rev,(candidate->>'name')::text AS name,(candidate->>'headline')::text AS headline
FROM profiles WHERE NOT archived ORDER BY lower(candidate->>'name'),id;
-- name: Profile :one
SELECT * FROM profiles WHERE id=$1 AND NOT archived;
-- name: NewProfile :one
INSERT INTO profiles(id,candidate) VALUES($1,$2) RETURNING id,rev;
-- name: UpdateProfile :one
UPDATE profiles SET candidate=$2,rev=rev+1 WHERE id=$1 AND rev=$3 AND NOT archived RETURNING id,rev;
-- name: ArchiveProfile :execrows
UPDATE profiles SET archived=true, rev=rev+1 WHERE id=$1 AND rev=$2 AND NOT archived;
-- name: Documents :many
SELECT id,name,digest FROM documents WHERE profile=$1 ORDER BY created DESC;
-- name: Document :one
SELECT * FROM documents WHERE profile=$1 AND id=$2;
-- name: DocumentPart :one
-- Read only the requested bytes through the active profile. Pagination of
-- a large PDF must not transfer the whole file per agent call.
SELECT d.digest,octet_length(d.content)::int AS size,
 substr(d.content,sqlc.arg(byte_offset)::int+1,sqlc.arg(byte_count)::int)::bytea AS content
FROM documents d JOIN profiles p ON d.profile=p.id
WHERE d.profile=sqlc.arg(profile) AND d.id=sqlc.arg(document) AND NOT p.archived;
-- name: SaveDocument :one
INSERT INTO documents (id,profile,name,digest,content) VALUES ($1,$2,$3,$4,$5)
ON CONFLICT(profile,digest) DO UPDATE SET digest=excluded.digest RETURNING id;

-- name: Searches :many
-- Keep every saved and currently selected search, regardless of ad hoc volume.
SELECT sqlc.embed(s), r.status, r.report, r.found, r.started
FROM searches s JOIN runs r ON r.id=s.active_run AND r.search_id=s.id
WHERE NOT s.archived AND (s.pinned OR s.id=sqlc.arg(selected)::text OR s.id IN (
 SELECT recent.id FROM searches recent
 WHERE NOT recent.archived AND NOT recent.pinned AND recent.updated > now()-interval '3 days'
 ORDER BY recent.updated DESC,recent.id LIMIT 15))
ORDER BY s.pinned DESC,s.updated DESC,s.id;
-- name: Search :one
SELECT * FROM searches WHERE id=$1 AND NOT archived;
-- name: LockSearch :one
SELECT * FROM searches WHERE id=$1 AND NOT archived FOR UPDATE;
-- name: NewSearch :one
INSERT INTO searches(id,criteria,pinned) VALUES ($1,$2,$3) RETURNING *;
-- name: ChangeSearch :one
-- A run has its own ID. Keep the criteria revision and the last complete
-- results visible on refresh. Edits must still invalidate the old matches.
UPDATE searches SET rev=CASE WHEN criteria=$2 AND pinned=$3 THEN rev ELSE rev+1 END,
 criteria=$2,pinned=$3,updated=now()
WHERE id=$1 AND rev=$4 AND NOT archived RETURNING *;
-- name: PinSearch :execrows
UPDATE searches SET pinned=true,updated=now() WHERE id=$1 AND rev=$2 AND NOT archived;
-- name: ArchiveSearch :execrows
UPDATE searches SET archived=true,rev=rev+1 WHERE id=$1 AND rev=$2 AND NOT archived;
-- name: Due :many
SELECT id,rev FROM searches WHERE NOT archived AND pinned AND due<=now() ORDER BY due LIMIT 5;
-- name: Run :one
SELECT * FROM runs WHERE id=$1;
-- name: StartRun :one
INSERT INTO runs(id,search_id,search_rev,request_hash) VALUES($1,$2,$3,$4) RETURNING *;
-- name: LinkRun :exec
UPDATE searches SET active_run=$2,updated=now(),due=CASE
 WHEN criteria->>'cadence'='daily' THEN now()+interval '1 day'
 WHEN criteria->>'cadence'='weekly' THEN now()+interval '7 days'
 ELSE 'infinity'::timestamptz END WHERE id=$1;
-- name: SetRunning :exec
UPDATE runs SET status='running',dequeued=now() WHERE id=$1 AND status='queued';
-- name: FinishRun :execrows
UPDATE runs SET status=$2, report=$3, found=$4, finished=now()
WHERE id=$1 AND status IN ('queued','running');
-- name: ExpireRuns :exec
UPDATE runs SET status='failed',finished=now(),report='Search timed out. Refresh to try again.'
WHERE (status='running' AND coalesce(dequeued,started)<now()-interval '80 minutes')
   OR (status='queued' AND started<now()-interval '2 hours');

-- name: ResolveOpening :one
SELECT coalesce(
 (SELECT p.opening FROM postings p WHERE p.source=$1 AND p.native_id=$2),
 (SELECT p2.opening FROM postings p2 WHERE p2.url=$3 ORDER BY p2.last_seen DESC,p2.opening LIMIT 1),
 sqlc.arg(canonical)::text
)::text AS id;
-- name: StoreAd :batchone
-- One statement per ad preserves alias order even when a provider moves a
-- role. Batch transport avoids four database round trips per observation.
WITH resolved AS (
 SELECT coalesce(
  (SELECT p.opening FROM postings p WHERE p.source=sqlc.arg(source)::text AND p.native_id=sqlc.arg(native_id)::text),
  (SELECT p2.opening FROM postings p2 WHERE p2.url=sqlc.arg(url)::text ORDER BY p2.last_seen DESC,p2.opening LIMIT 1),
  -- A companion employer feed may predate the shared key. Reattach
  -- only the identical requisition on the reader's verified peer.
  CASE WHEN sqlc.arg(peer_source)::text<>'' THEN (
    SELECT p.opening FROM postings p WHERE p.source=sqlc.arg(peer_source)::text
     AND p.native_id=sqlc.arg(native_id)::text
  ) END,
  -- A verified public Oracle alias can have saved history. Reattach
  -- only the same requisition number on its confirmed canonical site.
  CASE WHEN starts_with(sqlc.arg(source)::text,'oracle:') THEN (
    SELECT old.opening FROM crawl_boards a JOIN postings old ON old.source=a.source
    WHERE a.alias_of=sqlc.arg(source)::text AND a.provider='oracle' AND old.native_id=sqlc.arg(native_id)::text
    ORDER BY old.last_seen DESC,old.opening LIMIT 1
  ) END,
  sqlc.arg(canonical)::text
 ) AS id
), confirmed AS (
 -- A summary-only recheck must not discard a separately verified body.
 -- A new summary, a source change or a reopening still goes through the
 -- full revision rules. Compare legacy documents once, on first refresh.
 UPDATE openings o SET last_seen=now(),unlisted=false,
  listing_digest=coalesce(o.listing_digest,sha256(jsonb_send(o.listing)))
 WHERE o.id=(SELECT id FROM resolved)
  AND o.quality=sqlc.arg(quality)::int AND NOT o.closed
  AND CASE
   WHEN o.source=sqlc.arg(source)::text THEN
    CASE WHEN o.listing_digest IS NULL THEN o.listing=sqlc.arg(listing)
         ELSE sha256(jsonb_send(sqlc.arg(listing)::jsonb)) IN (o.listing_digest,o.summary_digest) END
   -- Keep a current, fully described advert when the matching Workday
   -- summary arrives. Missing or stale detail must yield to fresh evidence.
   WHEN sqlc.arg(peer_source)::text<>'' AND o.source=sqlc.arg(peer_source)::text
        AND starts_with(sqlc.arg(source)::text,'workday:') AND NOT o.unlisted
        AND o.title_terms=sqlc.arg(title_terms) AND o.listing->>'description'<>''
        AND sqlc.arg(listing)::jsonb->>'description'='' THEN EXISTS (
      SELECT FROM postings p WHERE p.source=o.source AND p.opening=o.id
       AND p.native_id=sqlc.arg(native_id)::text AND p.missing=0
       AND p.last_seen>now()-interval '36 hours')
   ELSE false END
 RETURNING o.id,o.first_seen
), current_ad AS (
 INSERT INTO openings(id,listing,source,quality,title_terms,match_terms,company_text,location_text,expires)
 SELECT resolved.id,sqlc.arg(listing),sqlc.arg(source),sqlc.arg(quality),sqlc.arg(title_terms),sqlc.arg(match_terms),
        coalesce(sqlc.arg(listing)::jsonb->>'company',''),concat_ws(' ',sqlc.arg(listing)::jsonb->>'location',sqlc.arg(listing)::jsonb->>'areas'),
        nullif(sqlc.arg(listing)::jsonb->>'expires','')::date
 FROM resolved WHERE NOT EXISTS(SELECT FROM confirmed)
 ON CONFLICT(id) DO UPDATE SET
 rev=openings.rev+CASE WHEN excluded.quality>=openings.quality AND (openings.closed OR openings.listing<>excluded.listing) THEN 1 ELSE 0 END,
 listing=CASE WHEN excluded.quality>=openings.quality AND openings.listing<>excluded.listing THEN excluded.listing ELSE openings.listing END,
 summary_digest=CASE WHEN excluded.quality>=openings.quality THEN NULL ELSE openings.summary_digest END,
 expires=CASE WHEN excluded.quality>=openings.quality THEN excluded.expires ELSE openings.expires END,
 company_text=CASE WHEN excluded.quality>=openings.quality THEN excluded.company_text ELSE openings.company_text END,
 location_text=CASE WHEN excluded.quality>=openings.quality THEN excluded.location_text ELSE openings.location_text END,
 title_terms=CASE WHEN excluded.quality>=openings.quality THEN excluded.title_terms ELSE openings.title_terms END,
 match_terms=CASE WHEN excluded.quality>=openings.quality AND openings.listing<>excluded.listing THEN excluded.match_terms ELSE openings.match_terms END,
 source=CASE WHEN excluded.quality>=openings.quality THEN excluded.source ELSE openings.source END,
 quality=greatest(openings.quality,excluded.quality),
 last_seen=CASE WHEN excluded.quality>=openings.quality THEN now() ELSE openings.last_seen END,
 unlisted=CASE WHEN excluded.quality>=openings.quality THEN false ELSE openings.unlisted END,
 closed=CASE WHEN excluded.quality>=openings.quality THEN false ELSE openings.closed END
 RETURNING id,rev,first_seen,listing
), snapshot AS (
 INSERT INTO revisions(opening,rev,listing)
 SELECT id,rev,listing FROM current_ad ON CONFLICT DO NOTHING
), result AS (
 SELECT id,first_seen FROM current_ad UNION ALL SELECT id,first_seen FROM confirmed
), observed AS (
 INSERT INTO postings(source,native_id,opening,url)
 SELECT sqlc.arg(source),sqlc.arg(native_id),id,sqlc.arg(url) FROM result
 ON CONFLICT(source,native_id) DO UPDATE SET last_seen=now(),missing=0,url=excluded.url
)
SELECT id,first_seen FROM result;
-- name: ExpireVacancies :exec
WITH inactive AS (
 UPDATE openings SET closed=true,rev=rev+1
 WHERE NOT closed AND expires<(now() AT TIME ZONE 'UTC')::date
 RETURNING id,rev,listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM inactive;

-- name: ImportPostingHints :exec
INSERT INTO posting_hints(source,native_id)
SELECT sqlc.arg(source)::text, unnest(sqlc.arg(ids)::text[])
ON CONFLICT DO NOTHING;

-- name: KnownReferences :many
-- A directory may only link recent postings. Revisit older native IDs
-- even when they roll off that directory. A hint can never close a role.
WITH recent AS (
 SELECT p.native_id,p.last_seen FROM postings p WHERE p.source=$1 AND p.missing<2
 AND last_seen>=now()-interval '28 days'
 ORDER BY last_seen DESC,native_id LIMIT 3000
), hints AS (
 SELECT h.native_id FROM posting_hints h WHERE h.source=$1
 ORDER BY native_id LIMIT 4096
)
SELECT all_ids.native_id FROM (
 SELECT native_id,last_seen FROM recent
 UNION ALL
 SELECT native_id,NULL::timestamptz FROM hints
) all_ids GROUP BY all_ids.native_id
ORDER BY max(last_seen) DESC NULLS LAST,all_ids.native_id;

-- name: WithdrawPostings :exec
-- Positive, ID-specific evidence from the source itself. Other aliases
-- of the same role must also be inactive before CloseMissing closes it.
UPDATE postings SET missing=2 WHERE source=sqlc.arg(source)::text
 AND native_id=ANY(sqlc.arg(native_ids)::text[]) AND missing<2;

-- name: MissingAds :exec
-- Count omissions only across a complete observation. On a paginated
-- feed the first transaction may be hours older than the final page.
-- Losing one of several equivalent IDs is not an omission.
WITH absent AS (
 UPDATE postings SET missing=missing+1 WHERE source=sqlc.arg(source) AND last_seen<sqlc.arg(scan_started)::timestamptz AND missing<2
 RETURNING opening
)
UPDATE openings o SET unlisted=true WHERE o.source=sqlc.arg(source) AND NOT o.closed AND NOT o.unlisted
 AND o.last_seen<sqlc.arg(scan_started)::timestamptz AND o.id IN (SELECT opening FROM absent);
-- name: CloseMissing :exec
WITH inactive AS (
 UPDATE openings o SET closed=true,rev=rev+1 WHERE o.source=$1 AND NOT o.closed AND NOT EXISTS
 (SELECT 1 FROM postings p WHERE p.opening=o.id AND p.source=o.source AND p.missing<2)
 RETURNING o.id,o.rev,o.listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM inactive;
-- name: Opening :one
SELECT * FROM openings WHERE id=$1 AND source<>'web' AND quality>=2;
-- name: Sources :many
SELECT source,url FROM (
 SELECT DISTINCT ON (url) source,url,last_seen FROM postings
 WHERE opening=$1 AND source<>'web' ORDER BY url,last_seen DESC,source
) p ORDER BY last_seen DESC;
-- name: RelatedPortalOffers :many
-- Distinct agencies and requisitions may share a description. Keep both
-- histories and present the overlap only on confirmed, current offers.
SELECT o.id, (o.listing->>'title')::text AS title,
       (o.listing->>'company')::text AS company, coalesce(a.stage,'')::text AS stage
FROM catalog_openings o
LEFT JOIN applications a ON a.opening=o.id AND a.profile=sqlc.arg(person)::text
WHERE o.source='eures:portal' AND o.available AND o.id<>sqlc.arg(current_id)::text
 AND md5(o.listing->>'description')=md5(sqlc.arg(body)::text)
 AND o.listing->>'description'=sqlc.arg(body)::text
 AND o.listing->>'location'=sqlc.arg(place)::text
 AND coalesce(o.listing->>'areas','')=sqlc.arg(areas)::text
 AND coalesce(a.stage,'')<>'dismissed'
ORDER BY (a.stage IS NOT NULL) DESC, o.first_seen DESC, o.id
LIMIT 3;
-- name: RelatedBoardOffers :many
-- A startup can publish through YC and through its own ATS. Require
-- the same portfolio company (including the exact YC handle), title
-- and place. Compare public listings without combining their histories.
WITH peers AS MATERIALIZED (
 SELECT DISTINCT p.source
 FROM portfolio_boards own JOIN portfolio_companies m USING(company)
 JOIN portfolio_boards p ON p.company=own.company AND p.source<>own.source
 JOIN crawl_boards b ON b.source=p.source
 JOIN crawl_boards current_board ON current_board.source=own.source
 WHERE own.source=sqlc.arg(current_source)::text AND m.yc<>''
   AND p.employer='' AND own.employer=''
   AND b.alias_of IS NULL AND NOT b.nonproduction
   AND current_board.alias_of IS NULL AND NOT current_board.nonproduction
   AND ((p.source='yc:'||m.yc AND current_board.provider<>'yc')
     OR (own.source='yc:'||m.yc AND b.provider<>'yc'))
)
SELECT o.id,o.title,o.company,o.source,coalesce(a.stage,'')::text AS stage
FROM peers p CROSS JOIN LATERAL (
 SELECT c.id,c.title,c.company,c.source,c.first_seen FROM live_catalog c
 WHERE c.source=p.source AND lower(c.title)=lower(sqlc.arg(title)::text)
   AND c.location<>'' AND lower(c.location)=lower(sqlc.arg(place)::text)
 OFFSET 0
) o
LEFT JOIN applications a ON a.opening=o.id AND a.profile=sqlc.arg(person)::text
WHERE coalesce(a.stage,'')<>'dismissed'
ORDER BY (a.stage IS NOT NULL) DESC, o.first_seen DESC, o.id
LIMIT 3;
-- name: SaveMatches :copyfrom
INSERT INTO matches(search_id,search_rev,opening,opening_rev,fit) VALUES($1,$2,$3,$4,$5);
-- name: ClearMatches :exec
DELETE FROM matches WHERE search_id=$1;
-- name: Latest :many
-- Evaluate selective filters once. Counting and sorting the same narrow
-- result prevents a scan of the global arrival index when a team has fewer
-- than 40 postings. Read listing documents only for the selected page.
WITH visible AS MATERIALIZED (
 SELECT o.id,o.first_seen FROM live_catalog o
 WHERE (coalesce(cardinality(sqlc.arg(title_any)::text[]),0)=0 OR (' '||o.title_terms||' ') LIKE ANY(sqlc.arg(title_any)::text[]))
 AND (coalesce(cardinality(sqlc.arg(sources)::text[]),0)=0 OR
   CASE WHEN cardinality(sqlc.arg(sources)::text[])<=12 THEN o.source=ANY(sqlc.arg(sources)::text[])
   ELSE (o.source IN (SELECT unnest(sqlc.arg(sources)::text[]))) IS TRUE END)
 AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR o.source<>ALL(sqlc.arg(scoped_boards)::text[])
  OR (o.source,portfolio_employer(o.source,o.company,o.title)) IN
    (SELECT unnest(sqlc.arg(scoped_boards)::text[]),unnest(sqlc.arg(scoped_employers)::text[])))
 AND (NOT sqlc.arg(use_keywords)::boolean OR o.id IN (SELECT unnest(sqlc.arg(keyword_ids)::text[])))
 AND (sqlc.arg(term)::text='' OR strpos(lower(o.title||' '||o.company||' '||o.location), lower(sqlc.arg(term)::text))>0)
 AND NOT EXISTS (
   SELECT 1 FROM applications a WHERE a.profile=sqlc.arg(person)::text
   AND a.opening=o.id AND a.stage='dismissed')
)
SELECT o.id,o.rev,o.listing,o.source,o.quality,o.closed,o.first_seen,o.last_seen,
 coalesce(a.stage,'')::text AS stage, coalesce(a.rev,0)::int AS application_rev,
 coalesce(a.follow_up,'')::text AS follow_up, coalesce(a.next_action,'')::text AS next_action,
 (SELECT count(*) FROM visible) AS total,
 coalesce(o.last_seen<CASE WHEN observation.source='eures:portal' THEN now()-interval '36 hours'
    ELSE coalesce(observation.scan_started,observation.checked) END,false)::boolean AS stale
FROM (SELECT id,first_seen FROM visible ORDER BY first_seen DESC,id
      LIMIT 40 OFFSET sqlc.arg(skip_rows)::int) page
JOIN openings o ON o.id=page.id
LEFT JOIN applications a ON a.profile=sqlc.arg(person)::text AND a.opening=o.id
LEFT JOIN crawl_boards observation ON observation.source=o.source
ORDER BY page.first_seen DESC,page.id;

-- name: PlanSelection :exec
-- A saved search needs indexed lookup by match ID. Planning the same
-- statement for an unknown search also has to allow the entire catalog.
SET LOCAL plan_cache_mode = force_custom_plan;

-- name: Results :many
SELECT o.id,o.rev,o.listing,o.source,o.quality,o.closed,o.first_seen,o.last_seen,
 coalesce(a.stage,'')::text AS stage, coalesce(a.rev,0)::int AS application_rev,
 coalesce(a.follow_up,'')::text AS follow_up, coalesce(a.next_action,'')::text AS next_action,
 coalesce(m.fit,'{}'::jsonb) AS fit_json,coalesce(m.opening_rev,0)::int AS matched_rev,
 evidence.bucket::text AS bucket, count(*) OVER() AS total,
 coalesce(o.last_seen<CASE WHEN observation.source='eures:portal' THEN now()-interval '36 hours'
    ELSE coalesce(observation.scan_started,observation.checked) END,false)::boolean AS stale
FROM catalog_openings o
LEFT JOIN applications a ON a.profile=sqlc.arg(person)::text AND a.opening=o.id
LEFT JOIN matches m ON m.search_id=sqlc.arg(search)::text AND m.opening=o.id
 AND m.search_rev=(SELECT rev FROM searches WHERE id=sqlc.arg(search)::text)
-- Every search shares public board data. A failed board check also matters
-- to catalog-only searches, even when a different watchlist refreshed it.
LEFT JOIN crawl_boards observation ON observation.source=o.source
-- Rank before pagination. Keep the profile outside the stored public match.
LEFT JOIN LATERAL (
 SELECT count(*)::int AS hits FROM (
  SELECT 1 FROM unnest(sqlc.arg(skills)::text[]) AS skill(term)
  WHERE strpos(' ' || o.match_terms || ' ', skill.term) > 0
  LIMIT 5
 ) matched
) personal ON m.opening IS NOT NULL
-- A changed listing must be
-- rechecked even when the previous match looked perfect.
CROSS JOIN LATERAL (
 SELECT CASE
  WHEN m.opening IS NULL THEN 'all'
  WHEN m.opening_rev<>o.rev OR o.last_seen<CASE WHEN observation.source='eures:portal' THEN now()-interval '36 hours'
    ELSE coalesce(observation.scan_started,observation.checked) END THEN 'check'
  WHEN (m.fit->'conflicts'->>0) IS NOT NULL THEN 'flagged'
  WHEN (m.fit->'unknown'->>0) IS NOT NULL THEN 'check'
  ELSE 'match' END AS bucket
) evidence
WHERE (sqlc.arg(bucket)::text='all' OR evidence.bucket=sqlc.arg(bucket)::text)
AND (sqlc.arg(search)::text='' OR m.opening IS NOT NULL)
AND (coalesce(cardinality(sqlc.arg(source_filter)::text[]),0)=0 OR o.source=ANY(sqlc.arg(source_filter)::text[]))
 AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR o.source<>ALL(sqlc.arg(scoped_boards)::text[])
  OR (o.source,portfolio_employer(o.source,coalesce(o.company_text,o.listing->>'company',''),o.listing->>'title')) IN
    (SELECT unnest(sqlc.arg(scoped_boards)::text[]),unnest(sqlc.arg(scoped_employers)::text[])))
AND (NOT sqlc.arg(new_only)::boolean OR o.first_seen>=(
 SELECT r.started FROM runs r JOIN searches s ON s.active_run=r.id WHERE s.id=sqlc.arg(search)::text))
AND (CASE sqlc.arg(view)::text
 WHEN 'discover' THEN (o.available
       OR (o.source='manual' AND NOT o.closed AND 'manual'=ANY(sqlc.arg(source_filter)::text[]) AND sqlc.arg(search)::text=''))
  AND coalesce(a.stage,'')<>'dismissed'
 WHEN 'shortlist' THEN a.stage IN ('saved','preparing')
 WHEN 'review' THEN a.stage='preparing' AND
  (NOT a.approved OR a.opening_rev<>o.rev OR a.profile_rev<>sqlc.arg(profile_rev)::int)
 WHEN 'pipeline' THEN a.stage IN ('applied','interview','offer','rejected','withdrawn')
  AND (sqlc.arg(due_by)::text='' OR
      (a.stage IN ('applied','interview','offer') AND a.follow_up<>'' AND a.follow_up<=sqlc.arg(due_by)::text))
 WHEN 'dismissed' THEN a.stage='dismissed' ELSE false END)
-- Keep this as a membership test. An ANY index condition can rescan a
-- long ID array once per matching opening in a nested-loop plan.
AND (NOT sqlc.arg(use_keywords)::boolean OR
 (o.id IN (SELECT unnest(sqlc.arg(keyword_ids)::text[]))) IS TRUE)
AND (sqlc.arg(term)::text='' OR strpos(lower((o.listing->>'title')||' '||(o.listing->>'company')||' '||(o.listing->>'location')), lower(sqlc.arg(term)::text))>0)
ORDER BY CASE WHEN sqlc.arg(view)::text NOT IN ('discover','pipeline') THEN a.updated END DESC,
 CASE WHEN sqlc.arg(view)::text='pipeline' AND a.stage IN ('applied','interview','offer') THEN nullif(a.follow_up,'') END ASC NULLS LAST,
 CASE evidence.bucket WHEN 'match' THEN 0 WHEN 'flagged' THEN 3 ELSE 1 END,
 -- Prioritize relevant titles and explicit locations before skill bonuses.
 -- Older saved results lack these signals until their next refresh.
 CASE WHEN m.fit->>'roleHit'='true' THEN
  CASE WHEN m.fit->>'locationHit'<>'' THEN 0 WHEN m.fit->>'regionHit'<>'' THEN 1 ELSE 2 END
 ELSE 3 END,
 CASE WHEN (m.fit->>'score')::int > 0 THEN least(100,(m.fit->>'score')::int + personal.hits * 3) ELSE 0 END DESC,
 -- Compare only confirmed annual ranges in this search's currency. The
 -- minimum across every level is a conservative tie-break, not an offer.
 CASE WHEN evidence.bucket='match' THEN (m.fit->>'annualLow')::int END DESC NULLS LAST,
 coalesce((m.fit->>'preferredTitle')::boolean,false) DESC,
 CASE WHEN sqlc.arg(view)::text='pipeline' THEN a.updated END DESC, o.first_seen DESC,o.id
LIMIT 40 OFFSET sqlc.arg(skip_rows)::int;
-- name: Counts :one
SELECT count(*) FILTER(WHERE stage IN ('saved','preparing')) AS shortlist,
 count(*) FILTER(WHERE stage='preparing' AND (NOT approved OR profile_rev<>$2 OR opening_rev<>o.rev)) AS review,
 count(*) FILTER(WHERE stage IN ('applied','interview','offer')) AS pipeline,
 count(*) FILTER(WHERE stage IN ('applied','interview','offer') AND follow_up<>'' AND follow_up<=sqlc.arg(today)::text) AS due
FROM applications a JOIN openings o ON o.id=a.opening WHERE profile=$1 AND o.quality>=2 AND o.source<>'web';
-- name: Application :one
SELECT * FROM applications WHERE profile=$1 AND opening=$2;
-- name: CreateApplication :one
INSERT INTO applications(profile,opening,stage,notes,follow_up,next_action,packet,profile_rev,opening_rev,approved)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT DO NOTHING RETURNING rev;
-- name: UpdateApplication :one
UPDATE applications SET stage=$3,notes=$4,follow_up=$5,next_action=$6,packet=$7,profile_rev=$8,opening_rev=$9,
 approved=$10,rev=rev+1,updated=now() WHERE profile=$1 AND opening=$2 AND rev=$11 RETURNING rev;
-- name: RecordEvent :exec
INSERT INTO events(profile,opening,event,detail) VALUES($1,$2,$3,$4);
-- name: Timeline :many
SELECT event,detail,recorded FROM events WHERE profile=$1 AND opening=$2 ORDER BY id DESC LIMIT 100;
-- name: RecordCall :exec
INSERT INTO calls(route,model,outcome,latency,input_tokens,cached,output_tokens) VALUES($1,$2,$3,$4,$5,$6,$7);
-- name: Stats :many
SELECT route,outcome,count(*) AS calls,avg(latency)::float8 AS latency,
 sum(input_tokens) AS tokens, sum(cached) AS cached, sum(output_tokens) AS output_tokens
FROM calls WHERE recorded>now()-interval '7 days' GROUP BY route,outcome ORDER BY route,outcome;

-- name: SourceDone :one
SELECT EXISTS(SELECT 1 FROM run_sources WHERE run_id=$1 AND source=$2);
-- name: MarkSource :execrows
INSERT INTO run_sources(run_id,source,report,checked,complete,observed,added,next_offset,retry_after)
VALUES($1,$2,$3,now(),$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING;
-- name: RecentBoardReads :many
-- Keep the original receipt beside the latest automatic read. A sibling
-- tenant can extend a provider cooldown after this search has finished.
SELECT r.*, b.verified,b.checked AS latest_check,coalesce(b.report,'')::text AS latest_report,
 coalesce(b.complete,false)::boolean AS latest_complete,
 coalesce(b.retry_requested,false)::boolean AS retry_queued,
 coalesce(b.failures>0 AND b.alias_of IS NULL AND NOT b.nonproduction,false)::boolean AS failed,
 coalesce(cardinality(b.scan_ids),0)::int AS inspected, greatest(b.scan_total,0)::int AS inventory,
 c.retry_after,greatest(b.due,c.retry_after)::timestamptz AS next_check,
 coalesce(b.lease_until>now(),false)::boolean AS reading,
 coalesce(b.next_offset>0 AND b.failures=0 AND c.retry_after IS NULL,false)::boolean AS continuing
FROM (
 SELECT DISTINCT ON (rs.source) rs.source,rs.checked,rs.complete,rs.observed,rs.added,rs.report,rs.run_id
 FROM run_sources rs JOIN runs runs ON runs.id=rs.run_id
 WHERE runs.search_id=$1 AND rs.source<>'web' AND rs.checked IS NOT NULL
 ORDER BY rs.source,rs.checked DESC
) r LEFT JOIN crawl_boards original ON original.source=r.source
LEFT JOIN crawl_boards b ON b.source=coalesce(original.alias_of,r.source)
LEFT JOIN board_cooldowns c ON c.source=b.source;
-- name: SourceReports :many
SELECT source,report FROM run_sources WHERE run_id=$1 ORDER BY source;
-- name: CachedChoices :many
SELECT * FROM decisions WHERE fingerprint=ANY($1::text[]) AND at>now()-interval '30 days';
-- name: CacheChoice :exec
INSERT INTO decisions(fingerprint,route,choice) VALUES ($1,$2,$3)
ON CONFLICT(fingerprint) DO UPDATE SET route=excluded.route,choice=excluded.choice,at=now();
-- name: LockProfile :one
SELECT * FROM profiles WHERE id=$1 AND NOT archived FOR SHARE;
-- name: LockOpening :one
SELECT * FROM openings WHERE id=$1 AND source<>'web' AND quality>=2 FOR SHARE;
-- name: EditOpening :one
SELECT * FROM openings WHERE id=$1 AND source<>'web' AND quality>=2 FOR UPDATE;
-- name: LockRequest :exec
SELECT pg_advisory_xact_lock(hashtext($1::text));
-- name: SearchRun :one
SELECT id FROM runs WHERE search_id=$1 AND status IN ('queued','running');
-- name: OnBoard :many
-- A single OR with the title substring test can force PostgreSQL to tokenize
-- every description. Let the body search use its GIN index, then deduplicate
-- IDs before ordering and applying the retrieval limit.
WITH candidates AS (
 SELECT id FROM catalog_openings WHERE available AND (' ' || title_terms || ' ') LIKE ANY(sqlc.arg(patterns)::text[])
 UNION
 SELECT id FROM catalog_openings WHERE available AND NOT sqlc.arg(title_only)::boolean
  AND to_tsvector('simple',match_terms) @@ websearch_to_tsquery('simple',sqlc.arg(query)::text)
)
SELECT o.id,o.rev,o.listing,o.source,o.quality FROM catalog_openings o JOIN candidates c ON c.id=o.id
WHERE (coalesce(cardinality(sqlc.arg(sources)::text[]),0)=0 OR
   CASE WHEN cardinality(sqlc.arg(sources)::text[])<=12 THEN o.source=ANY(sqlc.arg(sources)::text[])
   ELSE (o.source IN (SELECT unnest(sqlc.arg(sources)::text[]))) IS TRUE END)
 AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR o.source<>ALL(sqlc.arg(scoped_boards)::text[])
  OR (o.source,portfolio_employer(o.source,coalesce(o.company_text,o.listing->>'company',''),o.listing->>'title')) IN
    (SELECT unnest(sqlc.arg(scoped_boards)::text[]),unnest(sqlc.arg(scoped_employers)::text[])))
 AND (coalesce(cardinality(sqlc.arg(qualifiers)::text[]),0)=0 OR (' '||o.title_terms||' ') LIKE ANY(sqlc.arg(qualifiers)::text[]))
ORDER BY ((' ' || o.title_terms || ' ') LIKE ANY(sqlc.arg(roles)::text[])) DESC,
  ((' ' || o.title_terms || ' ') LIKE ANY(sqlc.arg(patterns)::text[])) DESC, o.last_seen DESC,o.id LIMIT 1000;

-- name: TitleCursor :one
-- Review after the projection is complete. A null cursor with the
-- current rules means that no title scan is needed.
SELECT CASE WHEN title_rules=sqlc.arg(rules)::text THEN coalesce(title_cursor,'') ELSE '' END::text AS after_id
FROM crawl_control WHERE (SELECT ready FROM catalog_build)
 AND (title_rules<>sqlc.arg(rules)::text OR title_cursor IS NOT NULL)
FOR UPDATE SKIP LOCKED;

-- name: ReviewTitles :many
-- The small projection also contains the original punctuation for
-- recruiting labels. Reload only suspects from the full documents.
SELECT id,title_terms,title FROM catalog_cards
WHERE id>sqlc.arg(after_id)::text AND quality=3 AND NOT closed
 AND title_terms<>'' AND source NOT IN ('web','manual')
ORDER BY id LIMIT sqlc.arg(batch_size)::int;

-- name: RecheckTitles :many
SELECT id,rev,title_terms,coalesce(listing->>'title','')::text AS title FROM openings
WHERE id=ANY(sqlc.arg(ids)::text[]) AND quality=3 AND NOT closed AND source NOT IN ('web','manual');

-- name: RetireForms :execrows
-- If a provider corrected a title during the scan, keep the newer revision.
WITH rejected AS (
 SELECT unnest(sqlc.arg(ids)::text[]) AS id,unnest(sqlc.arg(revs)::int[]) AS rev
), inactive AS (
 UPDATE openings o SET closed=true,rev=o.rev+1 FROM rejected r
 WHERE o.id=r.id AND o.rev=r.rev AND NOT o.closed AND o.quality=3
 RETURNING o.id,o.rev,o.listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM inactive;

-- name: CheckpointTitles :exec
UPDATE crawl_control SET title_rules=sqlc.arg(rules)::text,title_cursor=nullif(sqlc.arg(after_id)::text,'')
WHERE title_rules<>sqlc.arg(rules)::text OR title_cursor IS DISTINCT FROM nullif(sqlc.arg(after_id)::text,'');

-- name: BackfillFields :execrows
-- Lock the rows we project so a concurrent board refresh wins. Each page
-- stands alone and is safe to retry after an interrupted catalog tick.
WITH page AS (
 SELECT id FROM openings WHERE company_text IS NULL AND source<>'web'
 ORDER BY id LIMIT 512 FOR UPDATE SKIP LOCKED
)
UPDATE openings o SET company_text=coalesce(o.listing->>'company',''),
 location_text=concat_ws(' ',o.listing->>'location',o.listing->>'areas')
FROM page WHERE page.id=o.id;

-- name: KeywordRows :many
-- Keyset scan over only the fields used by a compiled keyword expression.
-- Filter before the result limit. Do not fetch a large description or JSON
-- document for title-only searches. The same predicate serves quick filters.
-- Page the matches index BEFORE joining the listings. Filtering a saved
-- search must not walk the whole catalog or repeatedly sort every match.
-- Include an ineligible placeholder for each hidden match so even a page
-- of closed jobs advances the cursor instead of terminating it.
SELECT o.id, o.eligible, o.title_terms,
 (CASE WHEN sqlc.arg(need_body)::boolean THEN o.match_terms ELSE '' END)::text AS body,
 (CASE WHEN sqlc.arg(need_company)::boolean THEN coalesce(o.company_text,o.listing->>'company','') ELSE '' END)::text AS company,
 -- Geographic matching distinguishes separate areas and addresses, e.g.
 -- an eligible country code by itself versus the same letters in a city.
 (CASE WHEN sqlc.arg(need_places)::boolean
       THEN concat_ws(E'\n',o.listing->>'location',o.listing->>'areas')
       WHEN sqlc.arg(need_location)::boolean THEN coalesce(o.location_text,concat_ws(' ',o.listing->>'location',o.listing->>'areas'))
       ELSE '' END)::text AS location
FROM (
 (SELECT o.id, true AS eligible, o.title_terms, o.match_terms, o.listing, o.company_text, o.location_text
  FROM catalog_openings o
  WHERE sqlc.arg(search)::text='' AND o.id>sqlc.arg(after_id)::text
  AND (sqlc.arg(include_closed)::boolean OR o.available OR
    (o.source='manual' AND NOT o.closed AND 'manual'=ANY(sqlc.arg(sources)::text[])))
  AND (coalesce(cardinality(sqlc.arg(sources)::text[]),0)=0 OR
   CASE WHEN cardinality(sqlc.arg(sources)::text[])<=12 THEN o.source=ANY(sqlc.arg(sources)::text[])
   ELSE (o.source IN (SELECT unnest(sqlc.arg(sources)::text[]))) IS TRUE END)
  AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR o.source<>ALL(sqlc.arg(scoped_boards)::text[])
   OR (o.source,portfolio_employer(o.source,coalesce(o.company_text,o.listing->>'company',''),o.listing->>'title')) IN
     (SELECT unnest(sqlc.arg(scoped_boards)::text[]),unnest(sqlc.arg(scoped_employers)::text[])))
  AND (coalesce(cardinality(sqlc.arg(qualifiers)::text[]),0)=0 OR (' '||o.title_terms||' ') LIKE ANY(sqlc.arg(qualifiers)::text[]))
  ORDER BY o.id LIMIT sqlc.arg(batch_size)::int)
 UNION ALL
 SELECT m.opening, o.id IS NOT NULL, coalesce(o.title_terms,''), coalesce(o.match_terms,''), o.listing, o.company_text, o.location_text
 FROM (
  SELECT opening FROM matches
  WHERE sqlc.arg(search)::text<>'' AND search_id=sqlc.arg(search)::text
  AND opening>sqlc.arg(after_id)::text ORDER BY opening LIMIT sqlc.arg(batch_size)::int
 ) m
 LEFT JOIN LATERAL (
  SELECT id,title_terms,match_terms,listing,company_text,location_text FROM catalog_openings o WHERE o.id=m.opening
  AND (sqlc.arg(include_closed)::boolean OR o.available)
  AND (coalesce(cardinality(sqlc.arg(sources)::text[]),0)=0 OR
   CASE WHEN cardinality(sqlc.arg(sources)::text[])<=12 THEN o.source=ANY(sqlc.arg(sources)::text[])
   ELSE (o.source IN (SELECT unnest(sqlc.arg(sources)::text[]))) IS TRUE END)
  AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR o.source<>ALL(sqlc.arg(scoped_boards)::text[])
   OR (o.source,portfolio_employer(o.source,coalesce(o.company_text,o.listing->>'company',''),o.listing->>'title')) IN
     (SELECT unnest(sqlc.arg(scoped_boards)::text[]),unnest(sqlc.arg(scoped_employers)::text[])))
  AND (coalesce(cardinality(sqlc.arg(qualifiers)::text[]),0)=0 OR (' '||o.title_terms||' ') LIKE ANY(sqlc.arg(qualifiers)::text[]))
  LIMIT 1
 ) o ON true
) o ORDER BY o.id;

-- name: KeywordOpenings :many
SELECT o.id,o.rev,o.listing,o.source,o.quality FROM catalog_openings o
WHERE o.available AND o.id=ANY(sqlc.arg(ids)::text[]);

-- name: LockRegistry :exec
SELECT pg_advisory_xact_lock(106832988);

-- name: BoardTokens :many
SELECT source,slug FROM crawl_boards WHERE alias_of IS NULL AND NOT nonproduction
 AND lower(source)=ANY(sqlc.arg(tokens)::text[])
ORDER BY (origin='selected') DESC, (verified IS NOT NULL) DESC,created,source;

-- name: OracleAliases :many
SELECT a.source,b.slug FROM crawl_boards a JOIN crawl_boards b ON b.source=a.alias_of
WHERE a.provider='oracle' AND a.source=ANY(sqlc.arg(sources)::text[]) AND b.alias_of IS NULL;

-- name: OracleUnconfirmed :one
SELECT EXISTS (SELECT FROM unconfirmed_oracle WHERE source=$1)::boolean;

-- name: LinkOracleSite :execrows
-- Alias creation and membership handoff run under the registry lock.
-- A stale reader, chain, cycle or cross-tenant redirect cannot take over.
WITH linked AS (
 UPDATE crawl_boards a SET alias_of=b.source,lease='',lease_until='-infinity',
  checked=now(),verified=NULL,complete=false,observed=0,added=0,
  next_offset=0,scan_started=NULL,scan_ids=NULL,scan_total=0,retry_requested=false,
  report='Public Oracle address resolved to '||b.slug||'.'
 FROM crawl_boards b
 WHERE a.source=sqlc.arg(source) AND a.lease=sqlc.arg(lease) AND a.lease<>''
  AND a.provider='oracle' AND b.provider='oracle' AND a.source<>b.source
  AND a.alias_of IS NULL AND b.source=sqlc.arg(target) AND b.alias_of IS NULL
  AND split_part(a.slug,'.',1)=split_part(b.slug,'.',1) AND split_part(a.slug,'.',3)=split_part(b.slug,'.',3)
  AND split_part(b.slug,'.',4) ~ '^CX(_[1-9][0-9]*)?$'
  AND NOT EXISTS (SELECT FROM crawl_boards prior WHERE prior.alias_of=a.source)
 RETURNING a.source,a.alias_of,a.discovered,a.name,a.origin
), previous_links AS (
 DELETE FROM portfolio_boards p USING linked l WHERE p.source=l.source
 RETURNING p.company,p.via,p.employer
), new_links AS (
 INSERT INTO portfolio_boards(company,source,via,employer)
 SELECT company,sqlc.arg(target)::text,via,employer FROM previous_links
 ON CONFLICT(company,source) DO NOTHING
), invalidate AS (
 UPDATE catalog_totals SET visible=0,employers='{}',valid_until='-infinity'
 WHERE source IN (SELECT source FROM linked)
)
UPDATE crawl_boards b SET discovered=greatest(b.discovered,l.discovered),
 name=CASE WHEN b.name='' OR (l.origin='selected' AND b.origin<>'selected' AND l.name<>'') THEN l.name ELSE b.name END,
 origin=CASE WHEN l.origin='selected' THEN l.origin ELSE b.origin END
FROM linked l WHERE b.source=l.alias_of;
-- name: AddBoards :execrows
INSERT INTO crawl_boards(source,provider,slug,name,origin,discovered)
SELECT provider||':'||slug,provider,slug,name,sqlc.arg(origin)::text,
 CASE WHEN sqlc.arg(origin)::text='discovery' THEN now() END
FROM (SELECT unnest(sqlc.arg(providers)::text[]) AS provider,
             unnest(sqlc.arg(slugs)::text[]) AS slug,
             unnest(sqlc.arg(names)::text[]) AS name) input
WHERE sqlc.arg(origin)::text='selected' OR NOT EXISTS
 (SELECT 1 FROM crawl_boards b WHERE b.source=input.provider||':'||input.slug)
ON CONFLICT(source) DO UPDATE SET origin='selected',
 name=coalesce(nullif(excluded.name,''),crawl_boards.name)
WHERE excluded.origin='selected' AND (crawl_boards.origin<>'selected'
 OR (excluded.name<>'' AND excluded.name<>crawl_boards.name));

-- name: RecordDiscovered :exec
UPDATE crawl_boards SET discovered=now()
WHERE source=ANY(sqlc.arg(sources)::text[]);

-- name: TakeCatalog :execrows
UPDATE crawl_lanes SET lease=$1,lease_until=now()+interval '10 minutes'
WHERE lease_until<=now() AND lane=sqlc.arg(lane)::crawl_kind;

-- name: ReleaseCatalog :exec
UPDATE crawl_lanes SET lease='',lease_until='-infinity' WHERE lease=$1;

-- name: TakeYCSitemap :execrows
UPDATE crawl_control SET yc_due=now()+interval '30 minutes'
WHERE yc_due<=now() AND coalesce(yc_pause,'-infinity')<=now() AND NOT EXISTS (
 SELECT FROM crawl_boards WHERE provider='yc' AND retry_after>now());

-- name: YCSitemapDue :exec
UPDATE crawl_control SET yc_due=greatest(now()+interval '1 hour',sqlc.narg(due)::timestamptz,sqlc.narg(pause)::timestamptz),
 yc_pause=sqlc.narg(pause)::timestamptz;

-- name: DiscoverySlot :one
UPDATE crawl_control SET sequence_no=sequence_no+1,next_discovery=now()+interval '5 minutes'
WHERE next_discovery<=now() RETURNING sequence_no;

-- name: RecordDiscovery :exec
-- A transient failure gets one more turn at the same query. After two
-- consecutive failures advance so a broken query cannot block other sites.
UPDATE crawl_control SET last_discovery=now(),last_hits=$1,last_added=$2,last_report=$3,
 sequence_no=CASE WHEN $3<>'' AND last_report='' AND sequence_no>0
                  THEN sequence_no-1 ELSE sequence_no END,
 next_discovery=greatest(next_discovery,sqlc.narg(retry_after)::timestamptz);

-- name: TakePlatsbanken :one
UPDATE crawl_control SET platsbanken_due=now()+interval '1 minute'
WHERE platsbanken_due<=now()
RETURNING platsbanken_before,platsbanken_offset;

-- name: PausePlatsbanken :exec
UPDATE crawl_control SET platsbanken_failed=true,platsbanken_checked=now(),
 platsbanken_due=greatest(now()+interval '30 minutes',sqlc.narg(retry_after)::timestamptz);

-- name: RecordPlatsbanken :exec
WITH found AS (
 UPDATE crawl_boards SET platsbanken=now()
 WHERE source=ANY(sqlc.arg(sources)::text[])
)
UPDATE crawl_control SET platsbanken_checked=now(),platsbanken_failed=false,
 platsbanken_before=sqlc.arg(before_stamp)::text,platsbanken_offset=sqlc.arg(skip_rows)::int,
 platsbanken_due=CASE WHEN sqlc.arg(before_stamp)::text='' THEN now()+interval '6 hours' ELSE platsbanken_due END;

-- name: CatalogControl :one
SELECT sequence_no,last_discovery,last_hits,last_added,last_report,platsbanken_checked,platsbanken_failed FROM crawl_control;

-- name: ClaimBoard :one
-- One shared lease per board, including manual checks, watchlists and the
-- background crawler. Candidate discovery cannot lift a provider cooldown.
UPDATE crawl_boards SET lease=sqlc.arg(lease)::text,lease_until=now()+interval '7 minutes'
WHERE source=(
 SELECT b.source FROM crawl_boards b
 WHERE b.alias_of IS NULL AND NOT b.nonproduction AND b.lease_until<=now()
 -- PG19 can rewrite NOT IN as an anti join which repeatedly walks the
 -- entire cooldown list for every tenant. IS NOT TRUE keeps membership
 -- hashable once per claim and a NULL cannot suppress unrelated boards.
 AND (b.source IN (SELECT c.source FROM board_cooldowns c)) IS NOT TRUE
 AND (b.source=sqlc.arg(target)::text OR (sqlc.arg(target)::text='' AND b.due<=now()
      AND (sqlc.narg(greenhouse_only)::boolean IS NULL OR (b.provider='greenhouse')=sqlc.narg(greenhouse_only)::boolean)
      AND sqlc.narg(lane)::crawl_kind=CASE
        WHEN b.provider='tech' OR b.source=ANY(sqlc.arg(dedicated_sources)::text[]) THEN 'tech'::crawl_kind
        WHEN b.provider='yc' THEN 'yc'::crawl_kind
        WHEN b.provider='workday' THEN 'workday'::crawl_kind
        WHEN b.provider IN ('smartrecruiters','prospective','oracle','successfactors','phenom','employer','careers','eures','factorial','rippling','bamboohr','jazzhr','kula','freshteam','manatal','deel','recruiterflow','paylocity','trakstar','screenloop','join','jobscore','dover','lucca','pyjama','omnihr','moka','talentio','greeting','werecruit','homerun','humi','feishu','hibob','icims','employmenthero','keka','zoho','polymer','trinethire','adp','inhire','needle','hiringthing','ripplingats') THEN 'paged'::crawl_kind
        ELSE 'catalog'::crawl_kind END))
 -- Reserve alternate slots for the oldest directory handles. Even a
 -- continuous stream of new tenants cannot starve the initial sweep.
 ORDER BY CASE WHEN b.retry_requested THEN -1
               WHEN b.origin='selected' THEN 0
               -- Long initial portfolio sweeps must still service EURES.
               WHEN b.provider='eures' AND b.due<=now()-interval '5 minutes' THEN 0
               -- Give newly supported platforms a chance during the first
               -- sweep. Only one slot per mixed lane and tick can do this.
               -- Stop at the first successful read or three checked sites.
               WHEN sqlc.arg(first_provider)::boolean AND b.checked IS NULL
                    AND b.provider IN (
                     SELECT provider FROM crawl_boards
                     WHERE alias_of IS NULL AND NOT nonproduction
                     GROUP BY provider HAVING count(checked)<3 AND count(verified)=0
                    ) THEN 1
               -- Give configured priority boards one early visit. A blocked
               -- board waits in the same queue, and future refreshes and
               -- page continuations use their ordinary deadlines.
               WHEN b.checked IS NULL AND lower(b.source) IN
                    (SELECT unnest(sqlc.arg(initial_sources)::text[])) THEN 1
               -- Keep opted-in groups fresh during large directory
               -- imports. Only due boards can enter this group and shared
               -- providers retain their normal limits and cooldowns.
               WHEN b.failures<=1 AND b.source IN (
                   SELECT l.source FROM portfolio_boards l JOIN portfolio_companies m USING (company)
                   WHERE m.funds && sqlc.arg(refresh_funds)::text[]) THEN 1
               -- Keep resumed page cursors and established boards moving
               -- even when a new fund brings thousands of new tenants.
               WHEN b.verified IS NOT NULL AND (
                 (b.next_offset>0 AND b.due<=now()-interval '2 hours')
                 OR b.due<=now()-interval '12 hours') THEN 2
               WHEN b.verified IS NULL AND (b.checked IS NULL OR b.failures=1)
                 AND b.provider<>'yc' AND b.source IN (SELECT pb.source FROM portfolio_boards pb
                     JOIN portfolio_companies pm ON pm.company=pb.company
                     WHERE pm.funds && sqlc.arg(first_check_funds)::text[]) THEN 2
               -- Give an unreadable embed one retry before the ordinary backlog.
               WHEN b.provider='greenhouse' AND b.failures=1 AND b.verified IS NULL
                 AND b.report LIKE 'Incomplete board.%' THEN 3
               WHEN b.provider<>'greenhouse' AND b.origin='directory'
                AND (b.checked IS NULL OR b.source='eures:portal'
                  OR (b.next_offset>0 AND b.provider IN ('eures','workday') AND b.failures=0)
                  OR (b.retry_after IS NOT NULL AND b.failures<=1
                     AND (b.verified IS NULL OR b.next_offset>0))) THEN 3
               WHEN sqlc.arg(seed_turn)::boolean AND b.checked IS NULL AND b.origin='directory' THEN 3
               -- Repeated page continuations and first checks share the
               -- oldest-due queue. Neither can monopolize a busy lane.
               WHEN b.verified IS NOT NULL OR (b.checked IS NULL AND b.discovered IS NOT NULL) THEN 4
               ELSE 5 END,b.due,md5(b.source)
 FOR UPDATE SKIP LOCKED LIMIT 1
) RETURNING *;

-- name: RequestBoardRetry :one
-- Compare the exact failed observation inside the update. A replay, a
-- replaced observation, or a request racing a real check cannot reset
-- the cursor, repeat a retry, or bring a paused board forward.
UPDATE crawl_boards b SET retry_requested=true,
 due=least(b.due,greatest(now(),b.checked+interval '15 minutes'))
WHERE b.source=sqlc.arg(source)::text AND b.checked=sqlc.arg(checked_at)::timestamptz
 AND b.alias_of IS NULL AND NOT b.nonproduction AND b.failures>0 AND NOT b.retry_requested
 AND b.lease_until<=now() AND NOT EXISTS (SELECT FROM board_cooldowns c WHERE c.source=b.source)
RETURNING b.due;

-- name: PrioritizeFirstCheck :one
-- Change queue order only. The original due time, any provider pause
-- and all ownership checks still apply when a worker takes the board.
UPDATE crawl_boards b SET retry_requested=true
WHERE b.source=sqlc.arg(source)::text AND b.checked IS NULL AND b.verified IS NULL
 AND b.alias_of IS NULL AND NOT b.nonproduction AND b.failures=0 AND NOT b.retry_requested
 AND b.lease_until<=now() AND NOT EXISTS (SELECT FROM board_cooldowns c WHERE c.source=b.source)
RETURNING b.due;

-- name: SavedDescriptionPage :many
-- Follow the existing matches index after publication. This also covers
-- searches saved before upgrade. Keep priority work off the search path.
WITH pending AS MATERIALIZED (
 SELECT s.id,s.rev,s.active_run,
  CASE WHEN p.run_id=s.active_run THEN p.after_id ELSE '' END AS after_id
 FROM searches s JOIN runs r ON r.id=s.active_run AND r.search_id=s.id AND r.search_rev=s.rev
 LEFT JOIN description_progress p ON p.search_id=s.id
 WHERE s.pinned AND NOT s.archived AND r.status IN ('done','partial')
  AND (p.run_id IS DISTINCT FROM s.active_run OR p.after_id IS NOT NULL)
 ORDER BY p.checked NULLS FIRST,r.finished DESC,s.id LIMIT 1
), page AS MATERIALIZED (
 SELECT batch.opening FROM pending s CROSS JOIN LATERAL (
  SELECT m.opening FROM matches m
  WHERE m.search_id=s.id AND m.search_rev=s.rev AND m.opening>s.after_id
  ORDER BY m.opening LIMIT 256
 ) batch
), advance AS (
 INSERT INTO description_progress(search_id,run_id,after_id)
 SELECT s.id,s.active_run,(SELECT CASE WHEN count(*)=256 THEN max(opening) END FROM page)
 FROM pending s
 ON CONFLICT(search_id) DO UPDATE SET run_id=excluded.run_id,after_id=excluded.after_id,checked=now()
)
SELECT opening FROM page;

-- name: QueueDescriptions :exec
-- A saved match can raise priority but cannot reset a failed read's
-- cooldown. Repeated board confirmations leave existing work untouched.
INSERT INTO description_reads AS d(opening,source,rev,priority)
SELECT o.id,o.source,o.rev,sqlc.arg(priority)::boolean
FROM openings o JOIN crawl_boards b ON b.source=o.source
WHERE o.id=ANY(sqlc.arg(ids)::text[]) AND o.quality=3 AND NOT o.closed AND NOT o.unlisted
 AND b.provider IN ('workday','smartrecruiters','successfactors','jobvite')
 AND NOT b.nonproduction AND b.alias_of IS NULL
 AND o.summary_digest IS NULL AND o.listing->>'description'=''
 -- ON CONFLICT also locks unchanged rows. Skip those before insertion.
 AND NOT EXISTS (SELECT FROM description_reads prior WHERE prior.opening=o.id
    AND prior.source=o.source AND prior.rev=o.rev AND (prior.priority OR NOT sqlc.arg(priority)::boolean))
ORDER BY o.id
ON CONFLICT(opening) DO UPDATE SET
 source=excluded.source,rev=excluded.rev,priority=d.priority OR excluded.priority,
 requested=d.requested AND d.source=excluded.source AND d.rev=excluded.rev,
 due=CASE WHEN d.rev<>excluded.rev OR d.source<>excluded.source THEN now() ELSE d.due END,
 checked=CASE WHEN d.rev<>excluded.rev OR d.source<>excluded.source THEN NULL ELSE d.checked END,
 failures=CASE WHEN d.rev<>excluded.rev OR d.source<>excluded.source THEN 0 ELSE d.failures END
WHERE d.rev<>excluded.rev OR d.source<>excluded.source OR (excluded.priority AND NOT d.priority);

-- name: DescriptionState :one
SELECT (d.opening IS NOT NULL)::boolean AS queued,coalesce(d.requested,false)::boolean AS requested,
 (coalesce(d.failures,0)>0)::boolean AS failed,
 greatest(d.due,c.retry_after,CASE WHEN b.provider='workday' THEN (
  SELECT max(peer.retry_after)+interval '1 hour' FROM crawl_boards peer
  WHERE peer.provider='workday' AND split_part(peer.slug,'.',2)=split_part(b.slug,'.',2)
    AND peer.retry_after>now()-interval '1 hour'
 ) END)::timestamptz AS earliest
FROM crawl_boards b
LEFT JOIN description_reads d ON d.source=b.source AND d.opening=sqlc.arg(opening) AND d.rev=sqlc.arg(rev)
LEFT JOIN board_cooldowns c ON c.source=b.source
WHERE b.source=sqlc.arg(source) AND b.verified IS NOT NULL AND b.alias_of IS NULL AND NOT b.nonproduction;

-- name: RequestDescription :execrows
-- An operator may prioritize one exact summary before the next board sweep.
-- This never changes the task's due time or an existing provider pause.
INSERT INTO description_reads AS d(opening,source,rev,requested)
SELECT o.id,o.source,o.rev,true FROM catalog_openings o JOIN crawl_boards b ON b.source=o.source
WHERE o.id=sqlc.arg(opening) AND o.rev=sqlc.arg(rev) AND o.available AND o.listing->>'description'=''
 AND b.provider IN ('workday','smartrecruiters','successfactors','jobvite')
 AND b.verified IS NOT NULL AND b.alias_of IS NULL AND NOT b.nonproduction
ON CONFLICT(opening) DO UPDATE SET requested=true
WHERE d.source=excluded.source AND d.rev=excluded.rev AND NOT d.requested;

-- name: ClaimDescription :one
-- One candidate per eligible board bounds the sort even with a long queue
-- on a paused provider. Lease the same row as board checks. Never consume a
-- recovering Workday shard's first visit or preempt an operator retry.
WITH task AS MATERIALIZED (
 SELECT b.source,b.provider,b.slug,d.opening,d.rev
 FROM crawl_boards b CROSS JOIN LATERAL (
    SELECT r.opening,r.rev,r.requested,r.priority,r.due FROM description_reads r
    WHERE r.source=b.source AND r.due<=now()
    ORDER BY r.requested DESC,r.priority DESC,r.due,r.opening LIMIT 1
 ) d
 WHERE b.provider IN ('workday','smartrecruiters','successfactors','jobvite')
 AND b.verified IS NOT NULL AND NOT b.nonproduction AND b.alias_of IS NULL
 AND b.lease_until<=now() AND NOT b.retry_requested
 AND (b.source IN (SELECT c.source FROM board_cooldowns c)) IS NOT TRUE
 AND (b.provider<>'workday' OR (sqlc.arg(workday)::boolean AND
   (split_part(b.slug,'.',2) IN (
     SELECT split_part(peer.slug,'.',2) FROM crawl_boards peer
     WHERE peer.provider='workday' AND
      (peer.retry_after>now()-interval '1 hour' OR peer.lease_until>now() OR peer.checked>now()-interval '10 seconds')
   )) IS NOT TRUE))
 ORDER BY d.requested DESC,d.priority DESC,d.due,d.opening LIMIT 1 FOR UPDATE OF b SKIP LOCKED
), taken AS (
 UPDATE crawl_boards b SET lease=sqlc.arg(lease)::text,lease_until=now()+interval '2 minutes'
 FROM task t WHERE b.source=t.source RETURNING b.source
)
SELECT t.opening,t.rev,t.source,t.provider,t.slug,o.listing,
 (o.rev=t.rev AND o.source=t.source AND o.available)::boolean AS active,
 coalesce((SELECT min(p.native_id) FROM postings p
   WHERE p.opening=t.opening AND p.source=t.source AND p.url=o.listing->>'url' AND p.missing=0
   HAVING count(*)=1),'')::text AS native
FROM task t JOIN taken ON taken.source=t.source JOIN catalog_openings o ON o.id=t.opening;

-- name: ReleaseDescription :execrows
-- Guard a late response with the lease, without touching the crawl cursor,
-- inventory, failure count, or any of the board's observation timestamps.
UPDATE crawl_boards SET lease='',lease_until='-infinity',
 retry_after=greatest(retry_after,sqlc.narg(paused)::timestamptz)
WHERE source=sqlc.arg(source)::text AND lease=sqlc.arg(lease)::text AND lease_until>now();

-- name: EnrichOpening :execrows
-- This is evidence for one description, never an inventory confirmation.
-- Leave last_seen and the provider receipts entirely under board control.
WITH enriched AS (
 UPDATE openings o SET summary_digest=coalesce(o.summary_digest,o.listing_digest,sha256(jsonb_send(o.listing))),
  listing=jsonb_set(o.listing,'{description}',to_jsonb(sqlc.arg(body)::text)),match_terms=sqlc.arg(match_terms),rev=o.rev+1
 WHERE o.id=sqlc.arg(opening) AND o.source=sqlc.arg(source) AND o.rev=sqlc.arg(rev)
  AND o.quality=3 AND NOT o.closed AND NOT o.unlisted AND o.listing->>'description'<>sqlc.arg(body)::text
 RETURNING o.id,o.rev,o.listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM enriched;

-- name: WithdrawDetail :execrows
-- An explicit inactive response only concerns the claimed requisition.
-- Sibling CTEs see the same snapshot, so exclude the ID just withdrawn
-- when testing for another live reference, as in CloseMissing.
WITH withdrawn AS (
 UPDATE postings p SET missing=2 FROM openings prev
 WHERE p.source=sqlc.arg(source) AND p.opening=sqlc.arg(opening)
  AND p.native_id=sqlc.arg(native_id) AND p.missing=0
  AND prev.id=p.opening AND prev.source=p.source AND prev.rev=sqlc.arg(rev)
  AND prev.quality=3 AND NOT prev.closed AND NOT prev.unlisted AND p.url=prev.listing->>'url'
 RETURNING p.opening
), inactive AS (
 UPDATE openings o SET closed=true,rev=o.rev+1
 WHERE o.id IN (SELECT opening FROM withdrawn) AND o.rev=sqlc.arg(rev)
  AND NOT EXISTS (SELECT FROM postings other WHERE other.opening=o.id AND other.source=o.source
    AND other.native_id<>sqlc.arg(native_id) AND other.missing<2)
 RETURNING o.id,o.rev,o.listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM inactive;

-- name: FinishDescription :exec
UPDATE description_reads SET rev=rev+sqlc.arg(bump)::int,checked=now(),requested=false,
 failures=CASE WHEN sqlc.arg(success)::boolean THEN 0 ELSE failures+1 END,
 due=greatest(sqlc.narg(paused)::timestamptz,now()+CASE
  WHEN sqlc.arg(success)::boolean AND (priority OR requested) THEN interval '7 days'
  WHEN sqlc.arg(success)::boolean THEN interval '30 days'
  WHEN failures=0 THEN interval '1 hour'
  WHEN failures=1 THEN interval '1 day' ELSE interval '7 days' END)
WHERE opening=sqlc.arg(opening) AND source=sqlc.arg(source) AND rev=sqlc.arg(rev)::int;

-- name: DiscardDescription :exec
DELETE FROM description_reads WHERE opening=$1 AND source=$2 AND rev=$3;

-- name: RecentWorkdayPause :one
-- The cooldown applies to the whole Workday shard. For one hour after
-- a recorded pause ends, spend each permitted visit on one unread page.
-- A successful check on an unrelated shard is never evidence of recovery.
SELECT EXISTS (
 SELECT FROM crawl_boards
 WHERE provider='workday' AND retry_after>now()-interval '1 hour'
   AND split_part(slug,'.',2)=split_part(sqlc.arg(handle)::text,'.',2)
)::boolean;

-- name: BoardWait :one
SELECT b.next_offset,(b.lease_until>now())::boolean AS busy,c.retry_after
FROM crawl_boards b LEFT JOIN board_cooldowns c ON c.source=b.source
WHERE b.source=$1;

-- name: BoardRecord :one
SELECT * FROM crawl_boards WHERE source=$1;

-- name: FinishBoard :execrows
UPDATE crawl_boards SET lease='',lease_until='-infinity',retry_requested=false,checked=now(),complete=sqlc.arg(complete),
 observed=sqlc.arg(observed),added=sqlc.arg(added),report=sqlc.arg(report),
 name=CASE WHEN name='' THEN sqlc.arg(company)::text ELSE name END,
 verified=CASE WHEN sqlc.arg(success)::boolean THEN now() ELSE verified END,
 failures=CASE WHEN sqlc.arg(success)::boolean THEN 0 ELSE failures+1 END,
 scan_started=sqlc.narg(scan_started)::timestamptz,scan_ids=sqlc.narg(scan_ids)::text[],scan_total=sqlc.arg(scan_total),
 retry_after=sqlc.narg(retry_after)::timestamptz,next_offset=sqlc.arg(next_offset),
 due=greatest(sqlc.narg(retry_after)::timestamptz,
     now()+CASE WHEN source='eures:portal' AND sqlc.arg(success)::boolean THEN
                     greatest(interval '30 seconds',(SELECT greatest(min(due),now())-now() FROM eures_topics))
                WHEN source='eures:portal' AND sqlc.arg(portal_busy)::boolean AND failures=0 THEN interval '2 minutes'
                WHEN source='eures:portal' AND sqlc.arg(portal_busy)::boolean AND failures=1 THEN interval '10 minutes'
                WHEN source='eures:portal' AND NOT sqlc.arg(success)::boolean THEN interval '1 hour'
                WHEN NOT sqlc.arg(success)::boolean AND (sqlc.arg(dedicated)::boolean OR provider IN ('tech','yc','careers','factorial','rippling','manatal','deel','recruiterflow','paylocity','trakstar','screenloop','join','jobscore','dover','lucca','pyjama','omnihr','moka','talentio','greeting','werecruit','homerun','humi','feishu','hibob','icims','employmenthero','keka','zoho','polymer','trinethire','adp','inhire','needle','hiringthing','ripplingats','bamboohr','freshteam','kula','jazzhr')) THEN
                   CASE WHEN failures=0 THEN interval '15 minutes' WHEN failures<3 THEN interval '1 hour' ELSE interval '1 day' END
                WHEN NOT sqlc.arg(success)::boolean AND failures>=2 THEN interval '7 days'
                WHEN NOT sqlc.arg(success)::boolean AND failures=0 AND (provider='eures' OR sqlc.narg(retry_after)::timestamptz IS NOT NULL) THEN interval '1 hour'
                WHEN NOT sqlc.arg(success)::boolean THEN interval '1 day'
                WHEN sqlc.arg(next_offset)::int>0 AND (provider IN ('tech','yc') OR sqlc.arg(dedicated)::boolean) THEN interval '30 seconds'
                WHEN sqlc.arg(next_offset)::int>0 AND provider IN ('eures','ashby','careers','factorial','rippling','manatal','deel','recruiterflow','paylocity','trakstar','screenloop','join','jobscore','dover','lucca','pyjama','omnihr','moka','talentio','greeting','werecruit','homerun','humi','feishu','hibob','icims','employmenthero','keka','zoho','polymer','trinethire','adp','inhire','needle','hiringthing','ripplingats','bamboohr','freshteam','kula','jazzhr') THEN interval '2 minutes'
                WHEN sqlc.arg(next_offset)::int>0 AND provider='workday' THEN interval '15 minutes'
                WHEN sqlc.arg(next_offset)::int>0 AND provider IN ('employer','successfactors') THEN interval '30 minutes'
                WHEN sqlc.arg(next_offset)::int>0 THEN interval '1 hour'
                ELSE interval '1 day' END)
WHERE source=sqlc.arg(source) AND lease=sqlc.arg(lease);

-- name: TrackedProviders :many
SELECT provider,count(*)::int AS total,
 count(*) FILTER(WHERE verified IS NOT NULL)::int AS verified,
 count(*) FILTER(WHERE discovered IS NOT NULL)::int AS discovered,
 count(*) FILTER(WHERE checked IS NULL)::int AS pending,
 count(*) FILTER(WHERE failures>0)::int AS failing
FROM crawl_boards WHERE alias_of IS NULL AND NOT nonproduction GROUP BY provider ORDER BY provider;

-- name: BrowseBoards :many
-- A limited provider can return just a few pages on its last visit. Count
-- searchable openings separately, only for the visible boards.
SELECT b.*, c.retry_after, (SELECT count(*)::int FROM live_catalog o WHERE o.source=b.source) AS cached
FROM (
SELECT source,provider,slug,name,origin,discovered,platsbanken,verified,checked,observed,added,complete,
 report,due,failures,next_offset,retry_requested,(lease_until>now())::boolean AS reading,
 coalesce(cardinality(scan_ids),0)::int AS inspected,greatest(scan_total,0)::int AS inventory,count(*) OVER() AS total
FROM crawl_boards
WHERE alias_of IS NULL AND NOT nonproduction AND (sqlc.arg(provider)::text='' OR provider=sqlc.arg(provider))
 AND (sqlc.arg(term)::text='' OR strpos(lower(name||' '||slug),lower(sqlc.arg(term)))>0)
 AND CASE sqlc.arg(state)::text
  WHEN 'active' THEN verified IS NOT NULL
  WHEN 'discovered' THEN discovered IS NOT NULL
  WHEN 'platsbanken' THEN platsbanken IS NOT NULL
  WHEN 'pending' THEN checked IS NULL
  WHEN 'failing' THEN failures>0
  ELSE true END
ORDER BY (verified IS NOT NULL) DESC,checked DESC NULLS LAST,source
LIMIT 40 OFFSET sqlc.arg(skip_rows)::int
) b LEFT JOIN board_cooldowns c ON b.source=c.source
ORDER BY (b.verified IS NOT NULL) DESC,b.checked DESC NULLS LAST,b.source;

-- name: BoardNames :many
SELECT provider,slug,name FROM crawl_boards
WHERE alias_of IS NULL AND NOT nonproduction AND verified IS NOT NULL AND strpos(lower(name||' '||slug),lower(sqlc.arg(term)::text))>0
ORDER BY length(name||slug),source LIMIT 8;

-- name: WriteTime :one
SELECT now()::timestamptz AS at;

-- name: PortalTopics :many
SELECT * FROM eures_topics WHERE field<>'latest' ORDER BY field,lower(term);

-- name: NextPortalTopic :one
SELECT * FROM eures_topics ORDER BY due,id LIMIT 1;

-- name: AddPortalTopic :exec
INSERT INTO eures_topics(field,term,due) VALUES ($1,$2,'-infinity') ON CONFLICT DO NOTHING;

-- name: RemovePortalTopic :exec
DELETE FROM eures_topics WHERE field=$1 AND field<>'latest' AND lower(term)=lower(sqlc.arg(term)::text);

-- name: WakePortal :exec
UPDATE crawl_boards SET due=greatest(now(),checked+interval '30 seconds',retry_after)
WHERE source='eures:portal' AND failures=0;

-- name: FinishPortalTopic :exec
UPDATE eures_topics SET page=sqlc.arg(next_page)::int,total=sqlc.arg(total)::int,checked=now(),
 due=CASE WHEN field='latest' THEN now()+interval '6 hours'
          WHEN sqlc.arg(next_page)::int=1 THEN now()+interval '12 hours'
          ELSE now() END
WHERE id=sqlc.arg(id)::int;

-- name: DelayPortalTopic :exec
-- A topic-specific error leaves that cursor intact without preventing
-- the other terms from being tried once the board cooldown ends.
UPDATE eures_topics SET due=now()+CASE WHEN sqlc.arg(portal_busy)::boolean THEN interval '15 minutes' ELSE interval '1 hour' END
 WHERE id=sqlc.arg(id)::int;

-- name: PortalRechecks :many
SELECT p.native_id FROM postings p JOIN openings o ON p.opening=o.id
WHERE p.source='eures:portal' AND p.missing<2 AND NOT o.closed
 AND greatest(p.last_seen,p.inspected)<now()-interval '36 hours'
ORDER BY greatest(p.last_seen,p.inspected),p.native_id LIMIT 4;

-- name: InspectPortal :exec
-- A dropped index hit says nothing about the vacancy. Only a vacancy
-- with an explicit negative detail response is missing.
WITH unavailable AS (
 UPDATE postings SET inspected=now(),missing=missing+CASE WHEN native_id=ANY(sqlc.arg(gone)::text[]) THEN 1 ELSE 0 END
 WHERE source='eures:portal' AND missing<2 AND native_id=ANY(sqlc.arg(inspected_ids)::text[])
 RETURNING opening,missing
)
UPDATE openings o SET unlisted=true WHERE o.source='eures:portal' AND NOT o.closed AND NOT o.unlisted
 AND o.id IN (SELECT opening FROM unavailable WHERE missing>0);

-- name: DirectoryVersion :one
SELECT directory_version FROM crawl_control;

-- name: MarkDirectory :exec
UPDATE crawl_control SET directory_version=$1;

-- name: IncludeCompanies :exec
INSERT INTO portfolio_companies(company,name,domain,funds,yc,probe,due)
SELECT company,name,domain,string_to_array(groups_csv,','),yc,probe,
 CASE WHEN visited THEN now()+interval '7 days' ELSE now() END
FROM (SELECT unnest(sqlc.arg(companies)::text[]) AS company,
 unnest(sqlc.arg(names)::text[]) AS name,unnest(sqlc.arg(domains)::text[]) AS domain,
 unnest(sqlc.arg(memberships)::text[]) AS groups_csv,unnest(sqlc.arg(handles)::text[]) AS yc,
 unnest(sqlc.arg(probes)::boolean[]) AS probe,unnest(sqlc.arg(visited)::boolean[]) AS visited) items
ON CONFLICT(company) DO UPDATE SET
 funds=ARRAY(SELECT DISTINCT x FROM unnest(portfolio_companies.funds||excluded.funds) f(x) ORDER BY x),
 name=CASE WHEN sqlc.arg(snapshot)::boolean THEN excluded.name ELSE portfolio_companies.name END,
 yc=coalesce(nullif(excluded.yc,''),portfolio_companies.yc),
 probe=CASE WHEN sqlc.arg(snapshot)::boolean THEN excluded.probe ELSE portfolio_companies.probe END
WHERE NOT portfolio_companies.funds @> excluded.funds
 OR (excluded.yc<>'' AND portfolio_companies.yc<>excluded.yc)
 OR (sqlc.arg(snapshot)::boolean AND (portfolio_companies.name<>excluded.name OR portfolio_companies.probe<>excluded.probe));

-- name: MergeEmployerDomains :exec
-- Merge only a verified alias into a known, seeded employer. A conflicting
-- YC identity stays separate. Preserve investor memberships and independent
-- website discoveries. Requisitions, people and searches use different IDs.
WITH former AS (
 SELECT old.company AS former_site,cur.company AS current_site,old.funds
 FROM (SELECT unnest(sqlc.arg(previous_sites)::text[]) AS origin_site,
              unnest(sqlc.arg(current_sites)::text[]) AS target_site) pairs
 JOIN portfolio_companies old ON old.company=pairs.origin_site
 JOIN portfolio_companies cur ON cur.company=pairs.target_site
 WHERE old.company<>cur.company AND old.domain<>'' AND cur.domain<>''
   AND (old.yc='' OR old.yc=cur.yc)
), moved AS (
 INSERT INTO portfolio_boards(company,source,employer,via)
 SELECT f.current_site,b.source,b.employer,b.via FROM former f
 JOIN portfolio_boards b ON b.company=f.former_site
 ORDER BY f.current_site,b.source,f.former_site
 ON CONFLICT(company,source) DO NOTHING
), combined AS (
 UPDATE portfolio_companies cur
 SET funds=ARRAY(SELECT DISTINCT fund FROM former f,unnest(f.funds||cur.funds) r(fund)
                  WHERE f.current_site=cur.company ORDER BY fund)
 WHERE cur.company IN (SELECT current_site FROM former)
 RETURNING cur.company
)
DELETE FROM portfolio_companies old USING former f,combined c
 WHERE old.company=f.former_site AND c.company=f.current_site;

-- name: DetachFormerCompanies :exec
-- Withdraw only misattributed pairs identified in the directory. A company
-- may also be a direct investment of that fund, or a more recent discovery
-- of another fund. Never delete a crawl board, posting or saved search.
WITH removals AS (
 SELECT bad.site,array_agg(bad.fund) AS funds
 FROM (SELECT unnest(sqlc.arg(sites)::text[]) AS site,
              unnest(sqlc.arg(investors)::text[]) AS fund) bad
 GROUP BY bad.site
), corrected AS (
 SELECT m.company,ARRAY(SELECT item FROM unnest(m.funds) f(item)
                          WHERE item<>ALL(r.funds)) AS remaining
 FROM portfolio_companies m JOIN removals r ON r.site=m.company
 WHERE m.funds && r.funds
), orphaned AS (
 DELETE FROM portfolio_companies m USING corrected c
 WHERE m.company=c.company AND cardinality(c.remaining)=0 AND m.yc=''
)
UPDATE portfolio_companies m SET funds=c.remaining FROM corrected c
WHERE m.company=c.company AND cardinality(c.remaining)>0;

-- name: ReconcileDirectoryLinks :exec
-- A bundled correction may detach a board from the wrong employer.
-- Never remove a website discovery, a board or any of its openings.
DELETE FROM portfolio_boards p WHERE p.via='directory'
 AND NOT EXISTS (SELECT FROM (SELECT unnest(sqlc.arg(companies)::text[]) AS company,
     unnest(sqlc.arg(sources)::text[]) AS source) current_links
     WHERE current_links.company=p.company AND current_links.source=p.source);

-- name: IncludeLinks :exec
INSERT INTO portfolio_boards(company,source,via,employer)
SELECT DISTINCT unnest(sqlc.arg(companies)::text[]),unnest(sqlc.arg(sources)::text[]),sqlc.arg(via)::text,unnest(sqlc.arg(employers)::text[])
ON CONFLICT(company,source) DO UPDATE SET employer=excluded.employer
 WHERE portfolio_boards.employer<>excluded.employer;

-- name: AnalyzeDirectory :exec
-- This only runs after a bulk directory import. Stale statistics after
-- an empty restore can turn the reconciliation joins into nested scans.
ANALYZE crawl_boards, portfolio_companies, portfolio_boards;

-- name: PortfolioNames :exec
-- Keep labels for unambiguous directory accounts in step with corrections.
-- Operator labels and names supplied by a verified hiring board take priority.
UPDATE crawl_boards b SET name=owners.name
FROM (
 SELECT p.source,min(m.name) AS name FROM portfolio_boards p JOIN portfolio_companies m USING(company)
 WHERE p.employer=''
 GROUP BY p.source HAVING count(DISTINCT m.name)=1
) owners
WHERE b.source=owners.source AND b.origin<>'selected' AND b.name<>owners.name
 AND (b.name='' OR (b.origin='directory' AND b.provider IN ('ashby','lever','lever-eu','recruiterflow') AND b.verified IS NULL));

-- name: IncludeYCCompanies :exec
-- Preserve associations for historical YC records in a supplied directory.
INSERT INTO portfolio_companies(company,name,domain,funds,yc)
SELECT '@yc:'||h.slug,coalesce(nullif(b.name,''),h.slug),'',ARRAY['yc'],h.slug
FROM unnest(sqlc.arg(handles)::text[]) h(slug) JOIN crawl_boards b ON b.source='yc:'||h.slug
WHERE NOT EXISTS(SELECT FROM portfolio_companies m WHERE m.yc=h.slug AND m.yc<>'')
ON CONFLICT DO NOTHING;

-- name: ConnectYC :exec
INSERT INTO portfolio_boards(company,source,via)
SELECT m.company,b.source,'yc' FROM portfolio_companies m
JOIN crawl_boards b ON b.provider='yc' AND b.slug=m.yc
WHERE m.yc<>'' ON CONFLICT DO NOTHING;

-- name: ReconcileYC :exec
-- A website may have become known since the initial YC discovery.
-- Remove only the synthetic directory entry once the domain owns the handle.
DELETE FROM portfolio_companies pending
USING portfolio_companies identified
WHERE pending.company LIKE '@yc:%' AND pending.company='@yc:'||identified.yc AND identified.yc<>'' AND identified.domain<>''
 AND pending.yc=identified.yc AND pending.funds=ARRAY['yc']::text[];

-- name: ReconcileA16ZOwners :exec
-- A previously unrecognized shared domain can leave an empty company
-- entry. Only the exact reviewed profile can supersede it. Never discard
-- another investor, a linked board or a conflicting name.
DELETE FROM portfolio_companies pending
USING (SELECT unnest(sqlc.arg(profiles)::text[]) AS profile, unnest(sqlc.arg(domains)::text[]) AS domain) owners,
      portfolio_companies identified
WHERE pending.company=owners.profile AND pending.company LIKE '@a16z:%'
 AND pending.name=identified.name AND pending.domain='' AND pending.yc=''
 AND pending.funds=ARRAY['a16z']::text[] AND NOT pending.probe
 AND identified.company=owners.domain AND identified.domain=owners.domain
 AND identified.funds @> ARRAY['a16z']::text[]
 AND NOT EXISTS (SELECT FROM portfolio_boards b WHERE b.company=pending.company);

-- name: PortfolioSources :many
SELECT DISTINCT p.source,p.employer FROM portfolio_companies m JOIN portfolio_boards p USING(company)
JOIN crawl_boards b USING(source)
WHERE (sqlc.arg(group_id)::text='all' OR m.funds @> ARRAY[sqlc.arg(group_id)::text]
  OR (p.employer<>'' AND 'division:'||p.company=sqlc.arg(group_id)::text))
 AND b.alias_of IS NULL AND NOT b.nonproduction
ORDER BY p.source,p.employer;

-- name: PortfolioSummary :many
SELECT f.fund::text AS fund,count(*)::int AS companies,
 count(*) FILTER(WHERE s.boards>0)::int AS connected,
 count(*) FILTER(WHERE s.verified>0)::int AS verified,
 count(*) FILTER(WHERE s.pending>0)::int AS pending,
 count(*) FILTER(WHERE s.failing>0)::int AS failing
-- One combined membership per company regardless of how many investors list it.
FROM portfolio_status s CROSS JOIN LATERAL unnest(array_append(s.funds,'all'::text)) f(fund) GROUP BY f.fund;

-- name: PortfolioAvailability :many
-- Resolve one count per distinct board or brand, in the same snapshot
-- as the directory page. Use the same brand and team rules as browsing.
WITH scopes AS (
 SELECT p.source,p.employer,array_agg(p.company)::text[] AS companies
 FROM portfolio_companies m JOIN portfolio_boards p USING(company)
 JOIN crawl_boards b USING(source)
 WHERE (sqlc.arg(fund)::text='all' OR m.funds @> ARRAY[sqlc.arg(fund)::text]) AND b.alias_of IS NULL AND NOT b.nonproduction
 GROUP BY p.source,p.employer
)
SELECT s.source,s.employer,s.companies,
 CASE WHEN s.employer='' AND t.valid_until>now() THEN t.visible
      WHEN t.valid_until>now() AND t.employers IS NOT NULL
       THEN coalesce((t.employers->>s.employer)::int,0)
      WHEN t.source IS NULL AND (SELECT ready AND counted FROM catalog_build) THEN 0
      ELSE (SELECT count(*)::int FROM live_catalog o
            WHERE o.source=s.source AND (s.employer='' OR portfolio_employer(o.source,o.company,o.title)=s.employer)) END::int AS cached
FROM scopes s LEFT JOIN catalog_totals t ON t.source=s.source;

-- name: PortfolioCompanies :many
SELECT s.*,count(*) OVER() AS total,
 (SELECT m.probe FROM portfolio_companies m WHERE m.company=s.company)::boolean AS probe_enabled,
 (SELECT m.due FROM portfolio_companies m WHERE m.company=s.company)::timestamptz AS website_due
FROM portfolio_status s
WHERE (sqlc.arg(fund)::text='all' OR s.funds @> ARRAY[sqlc.arg(fund)::text]) AND
 (sqlc.arg(term)::text='' OR strpos(lower(s.name||' '||s.domain),lower(sqlc.arg(term)))>0)
 AND CASE sqlc.arg(state)::text
  WHEN 'hiring' THEN s.company IN (SELECT unnest(sqlc.arg(hiring)::text[]))
  WHEN 'verified' THEN s.verified>0
  WHEN 'pending' THEN s.pending>0
  WHEN 'failing' THEN s.failing>0
  WHEN 'unconnected' THEN s.boards=0
  ELSE true END
ORDER BY (sqlc.arg(term)::text<>'' AND lower(sqlc.arg(term)) IN (lower(s.name),lower(s.domain))) DESC,
 (s.company IN (SELECT unnest(sqlc.arg(hiring)::text[]))) DESC,
 (s.verified>0) DESC,(s.boards>0) DESC,lower(s.name),s.company
LIMIT 40 OFFSET sqlc.arg(skip_rows)::int;

-- name: PortfolioBoardList :many
SELECT p.company,p.employer,b.provider,b.slug,b.name,b.checked,b.verified,b.complete,b.report,b.failures,
 b.next_offset,b.due,c.retry_after,b.retry_requested,(b.lease_until>now())::boolean AS reading,
 coalesce(cardinality(b.scan_ids),0)::int AS inspected,greatest(b.scan_total,0)::int AS inventory
FROM portfolio_boards p JOIN crawl_boards b USING(source)
LEFT JOIN board_cooldowns c ON c.source=b.source
WHERE p.company=ANY(sqlc.arg(companies)::text[]) AND b.alias_of IS NULL AND NOT b.nonproduction
ORDER BY p.company,b.source;

-- name: NextCompany :one
-- Check the two first-visit groups in order. When there is no priority
-- work, claim the oldest due website from portfolio_due without sorting
-- the whole directory. A locked row never blocks a second worker.
UPDATE portfolio_companies SET due=now()+interval '15 minutes'
WHERE company=coalesce(
 (SELECT m.company FROM portfolio_companies m
  WHERE sqlc.arg(first_visit)::boolean AND m.probe AND m.due<=now() AND m.checked IS NULL
   AND m.funds && sqlc.arg(first_visit_funds)::text[]
   AND NOT EXISTS (SELECT FROM portfolio_boards p WHERE p.company=m.company)
  ORDER BY m.due,m.company FOR UPDATE OF m SKIP LOCKED LIMIT 1),
 (SELECT m.company FROM portfolio_companies m
  WHERE sqlc.arg(first_visit)::boolean AND m.probe AND m.due<=now() AND m.checked IS NULL
   AND m.funds && sqlc.arg(next_visit_funds)::text[]
   AND NOT EXISTS (SELECT FROM portfolio_boards p WHERE p.company=m.company)
  ORDER BY m.due,m.company FOR UPDATE OF m SKIP LOCKED LIMIT 1),
 (SELECT m.company FROM portfolio_companies m
  WHERE m.probe AND m.due<=now()
  ORDER BY m.due,m.company FOR UPDATE OF m SKIP LOCKED LIMIT 1)
)
RETURNING company,domain,name,yc;

-- name: MarkCompany :exec
UPDATE portfolio_companies SET checked=now(),report=sqlc.arg(report)::text,
 due=greatest(sqlc.narg(retry_after)::timestamptz,now()+CASE WHEN sqlc.arg(report)::text<>'' THEN interval '3 days' ELSE interval '14 days' END)
WHERE company=sqlc.arg(company);

-- name: BuildCatalog :execrows
-- One short transaction per slice. The trigger covers both concurrently
-- arriving IDs below the cursor and later revisions of already copied IDs.
WITH progress AS (
 SELECT after_id FROM catalog_build WHERE NOT ready FOR UPDATE SKIP LOCKED
), batch AS MATERIALIZED (
 SELECT o.id,o.source,o.quality,o.first_seen,o.last_seen,o.expires,o.closed,o.unlisted,
  coalesce(o.listing->>'title','') AS title,o.title_terms,coalesce(o.listing->>'company','') AS company,
  coalesce(o.listing->>'location','') AS location,coalesce(o.listing->>'areas','') AS areas
 FROM openings o WHERE o.id>(SELECT after_id FROM progress) ORDER BY o.id LIMIT sqlc.arg(batch_size)::int
), copied AS (
 INSERT INTO catalog_cards(id,source,quality,first_seen,last_seen,expires,closed,unlisted,title,title_terms,company,location,areas)
 SELECT * FROM batch ON CONFLICT DO NOTHING
)
UPDATE catalog_build SET after_id=coalesce((SELECT max(id) FROM batch),after_id),
 ready=(SELECT count(*) FROM batch)<sqlc.arg(batch_size)::int
WHERE EXISTS(SELECT FROM progress);

-- name: LiveTerms :many
-- Only the public, current catalog uses this path. Saved-search and
-- pipeline views keep their own historical membership rules. Stream in
-- physical order. Sorting by random posting IDs costs an index and heap
-- lookup per matching card without affecting final ranking or pagination.
-- Preserve an indexable equality for a small custom scope. A generic
-- plan cannot hash an ANY parameter and would walk every portfolio board
-- per job. Use a hashed subplan instead for large memberships.
SELECT o.id,o.title_terms,
 (CASE WHEN sqlc.arg(need_company)::boolean THEN o.company ELSE '' END)::text AS company,
 (CASE WHEN sqlc.arg(need_location)::boolean THEN concat_ws(E'\n',o.location,o.areas) ELSE '' END)::text AS location
FROM live_catalog o WHERE (coalesce(cardinality(sqlc.arg(sources)::text[]),0)=0 OR
   CASE WHEN cardinality(sqlc.arg(sources)::text[])<=12 THEN o.source=ANY(sqlc.arg(sources)::text[])
   ELSE (o.source IN (SELECT unnest(sqlc.arg(sources)::text[]))) IS TRUE END)
 AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR o.source<>ALL(sqlc.arg(scoped_boards)::text[])
  OR (o.source,portfolio_employer(o.source,o.company,o.title)) IN
    (SELECT unnest(sqlc.arg(scoped_boards)::text[]),unnest(sqlc.arg(scoped_employers)::text[])))
 AND (coalesce(cardinality(sqlc.arg(qualifiers)::text[]),0)=0 OR (' '||o.title_terms||' ') LIKE ANY(sqlc.arg(qualifiers)::text[]));
-- name: EnsureFeeds :exec
INSERT INTO portfolio_feeds(fund) SELECT unnest(sqlc.arg(funds)::text[])
ON CONFLICT DO NOTHING;

-- name: NextFeed :one
UPDATE portfolio_feeds SET due=now()+interval '10 minutes'
WHERE fund=(SELECT f.fund FROM portfolio_feeds f
 WHERE f.fund=ANY(sqlc.arg(enabled)::text[]) AND (f.fund='yc')=sqlc.arg(yc)::boolean
 AND f.due<=now() AND coalesce(f.retry_after,'-infinity')<=now()
 AND (f.fund<>'yc' OR NOT EXISTS(SELECT FROM crawl_control WHERE yc_pause>now())
  AND NOT EXISTS(SELECT FROM crawl_boards WHERE provider='yc' AND retry_after>now()))
 ORDER BY f.due,(f.fund='a16z-hiring') DESC,f.fund FOR UPDATE SKIP LOCKED LIMIT 1)
RETURNING fund;

-- name: MarkFeed :exec
UPDATE portfolio_feeds SET checked=now(),report=sqlc.arg(report)::text,
 retry_after=sqlc.narg(pause)::timestamptz,
 due=greatest(sqlc.narg(pause)::timestamptz,now()+
 CASE WHEN sqlc.arg(report)::text<>'' THEN interval '6 hours'
 WHEN fund IN ('yc','a16z-hiring') THEN interval '1 day' ELSE interval '4 days' END)
WHERE fund=sqlc.arg(fund);

-- name: QueueProfiles :exec
-- Existing YC companies with known websites are already on a separate
-- discovery schedule. New YC companies still need a directory profile.
INSERT INTO portfolio_profiles(fund,slug,sample)
SELECT sqlc.arg(fund)::text,p.slug,p.sample
 FROM (SELECT unnest(sqlc.arg(slugs)::text[]) AS slug,unnest(sqlc.arg(samples)::text[]) AS sample) p
WHERE sqlc.arg(fund)::text<>'yc' OR NOT EXISTS(
 SELECT FROM portfolio_companies m WHERE m.yc=p.slug AND m.yc<>'' AND m.domain<>'')
ON CONFLICT(fund,slug) DO UPDATE SET sample=excluded.sample,
 due=CASE WHEN portfolio_profiles.sample='' AND excluded.sample<>'' THEN now() ELSE portfolio_profiles.due END
WHERE portfolio_profiles.sample<>excluded.sample;

-- name: RetireProfiles :exec
-- Stop polling profiles no longer in this index. No membership, board,
-- vacancy, search history or operator action can be removed by a VC.
DELETE FROM portfolio_profiles WHERE fund=sqlc.arg(fund) AND NOT (slug=ANY(sqlc.arg(slugs)::text[]));

-- name: NextProfile :one
UPDATE portfolio_profiles SET due=now()+interval '15 minutes'
WHERE (fund,slug)=(
 SELECT p.fund,p.slug FROM portfolio_profiles p JOIN portfolio_feeds f USING(fund)
 WHERE p.due<=now() AND p.fund=ANY(sqlc.arg(enabled)::text[]) AND (p.fund='yc')=sqlc.arg(yc)::boolean
  AND coalesce(f.retry_after,'-infinity')<=now()
  AND (p.fund<>'yc' OR NOT EXISTS(SELECT FROM crawl_control WHERE yc_pause>now())
   AND NOT EXISTS(SELECT FROM crawl_boards WHERE provider='yc' AND retry_after>now()))
 ORDER BY CASE WHEN sqlc.arg(first_visit)::boolean AND p.checked IS NULL AND p.sample<>'' THEN 0 ELSE 1 END,
 p.due,(p.sample<>'') DESC,p.fund,p.slug FOR UPDATE OF p SKIP LOCKED LIMIT 1)
RETURNING fund,slug,sample;

-- name: MarkProfile :exec
UPDATE portfolio_profiles SET checked=now(),
 due=greatest(sqlc.narg(pause)::timestamptz, now()+
 CASE WHEN sqlc.arg(failed)::boolean THEN interval '4 days'
 WHEN fund='a16z-hiring' THEN interval '7 days' ELSE interval '21 days' END)
WHERE fund=sqlc.arg(fund) AND slug=sqlc.arg(slug);

-- name: PauseFeed :exec
UPDATE portfolio_feeds SET retry_after=greatest(retry_after,sqlc.arg(pause)::timestamptz)
WHERE fund=sqlc.arg(fund);

-- name: PauseYC :exec
UPDATE crawl_control SET yc_pause=greatest(yc_pause,sqlc.arg(pause)::timestamptz);

-- name: DirectoryChecks :many
SELECT f.fund,f.checked,f.report, f.retry_after,
 count(p.slug) FILTER(WHERE p.checked IS NULL)::int AS unchecked
FROM portfolio_feeds f LEFT JOIN portfolio_profiles p USING(fund)
GROUP BY f.fund ORDER BY f.fund;

-- name: PrimeTotals :exec
-- Build in the background. A concurrent mutation always wins, leaving
-- a dirty source that the reader will count directly until refreshed.
WITH first_pass AS (
 UPDATE catalog_build SET counted=true WHERE ready AND NOT counted RETURNING singleton
)
INSERT INTO catalog_totals(source,visible,valid_until)
SELECT source,count(*)::int,min(valid_until)
 FROM current_cards WHERE EXISTS (SELECT FROM first_pass) GROUP BY source
ON CONFLICT DO NOTHING;

-- name: LockTotals :many
-- The next statement gets a fresh snapshot after claiming these rows.
SELECT source FROM catalog_totals
WHERE (SELECT ready AND counted FROM catalog_build)
 AND (valid_until<=now() OR (employers IS NULL AND source IN (
      SELECT p.source FROM portfolio_boards p WHERE p.employer<>'')))
ORDER BY valid_until,source FOR UPDATE SKIP LOCKED LIMIT 128;

-- name: FillTotals :exec
-- Classify only shared boards. Record every employer on those boards so
-- new memberships can use the same snapshot. A missing label means zero.
WITH per_employer AS (
 SELECT s.source AS board,CASE WHEN s.source IN (SELECT p.source FROM portfolio_boards p WHERE p.employer<>'')
         THEN coalesce(portfolio_employer(o.source,o.company,o.title),'') END AS employer,
   count(o.id)::int AS n,min(o.valid_until) AS through_time
 FROM unnest(sqlc.arg(sources)::text[]) s(source) LEFT JOIN current_cards o ON o.source=s.source
 GROUP BY 1,2
)
UPDATE catalog_totals t SET visible=c.n, valid_until=c.through_time, employers=c.employers
FROM (
 SELECT board,sum(n)::int AS n,coalesce(min(through_time),'infinity') AS through_time,
        jsonb_object_agg(employer,n) FILTER(WHERE employer IS NOT NULL) AS employers
 FROM per_employer GROUP BY board
) c WHERE t.source=c.board;

-- name: Browse :many
-- Fast path for unfiltered browsing. The counts and the page use the
-- same snapshot. Count directly on dirty, expired or unclassified boards.
-- Count each employer once, even when several companies name the same team.
WITH requested AS MATERIALIZED (
 SELECT DISTINCT s.board,s.employer FROM (
   SELECT unnest(sqlc.arg(scoped_boards)::text[]) AS board,unnest(sqlc.arg(scoped_employers)::text[]) AS employer
 ) s
), available AS NOT MATERIALIZED (
 SELECT o.id,o.source,o.first_seen FROM current_cards o
 WHERE (coalesce(cardinality(sqlc.arg(sources)::text[]),0)=0 OR o.source=ANY(sqlc.arg(sources)::text[]))
 AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR o.source<>ALL(sqlc.arg(scoped_boards)::text[])
  OR (o.source,portfolio_employer(o.source,o.company,o.title)) IN
    (SELECT board,employer FROM requested))
), totals AS (
 SELECT coalesce(sum(CASE WHEN t.valid_until>now()
   AND (coalesce(cardinality(sqlc.arg(scoped_boards)::text[]),0)=0 OR t.source<>ALL(sqlc.arg(scoped_boards)::text[]))
   THEN t.visible
   WHEN t.valid_until>now() AND t.employers IS NOT NULL THEN
     (SELECT coalesce(sum((t.employers->>r.employer)::int),0)::int FROM requested r WHERE r.board=t.source)
   ELSE (SELECT count(*)::int FROM available v WHERE v.source=t.source) END),0) AS listed
 FROM catalog_totals t
 WHERE coalesce(cardinality(sqlc.arg(sources)::text[]),0)=0 OR t.source=ANY(sqlc.arg(sources)::text[])
)
SELECT o.id,o.rev,o.listing,o.source,o.quality,o.closed,o.first_seen,o.last_seen,
 coalesce(a.stage,'')::text AS stage, coalesce(a.rev,0)::int AS application_rev,
 coalesce(a.follow_up,'')::text AS follow_up, coalesce(a.next_action,'')::text AS next_action,
 ((SELECT listed FROM totals) - (SELECT count(*) FROM applications d JOIN available v ON v.id=d.opening
  WHERE d.profile=sqlc.arg(person)::text AND d.stage='dismissed'))::bigint AS total,
 coalesce(o.last_seen<CASE WHEN observation.source='eures:portal' THEN now()-interval '36 hours'
    ELSE coalesce(observation.scan_started,observation.checked) END,false)::boolean AS stale
FROM (SELECT id,first_seen FROM available v
      WHERE (SELECT ready AND counted FROM catalog_build)
      AND NOT EXISTS (SELECT FROM applications d WHERE d.profile=sqlc.arg(person)::text
                         AND d.opening=v.id AND d.stage='dismissed')
      ORDER BY first_seen DESC,id LIMIT 40 OFFSET sqlc.arg(skip_rows)::int) page
JOIN openings o ON o.id=page.id
LEFT JOIN applications a ON a.profile=sqlc.arg(person)::text AND a.opening=o.id
LEFT JOIN crawl_boards observation ON observation.source=o.source
ORDER BY page.first_seen DESC,page.id;

-- name: CareerEdition :one
SELECT * FROM career_editions WHERE profile=$1 AND (sqlc.arg(revision)::int=0 OR rev=sqlc.arg(revision))
ORDER BY rev DESC LIMIT 1;
-- name: CareerHistory :many
SELECT rev,(draft->>'title')::text AS title,created FROM career_editions
WHERE profile=$1 ORDER BY rev DESC LIMIT 40;
-- name: SaveCareer :one
-- Two editors with the same base revision contend for the same unique key.
INSERT INTO career_editions(profile,rev,draft)
SELECT sqlc.arg(profile)::text,sqlc.arg(previous)::int+1,sqlc.arg(draft)
WHERE sqlc.arg(previous)::int=coalesce((SELECT max(rev) FROM career_editions WHERE profile=sqlc.arg(profile)),0)
ON CONFLICT DO NOTHING RETURNING rev;

-- name: TrainingProgress :many
-- A newer draft must not erase the previous assessment. Project only the
-- four scores from the last rated workbook, never code, answers or notes.
SELECT p.lesson,p.rev,p.in_progress,p.attempts,p.streak,p.days,p.due,p.updated,
 ARRAY(SELECT jsonb_array_elements_text(a.work->'interview'->'rubric')::int)::int[] AS last_rubric
FROM training_progress p
LEFT JOIN LATERAL (
 SELECT work FROM training_attempts
 WHERE profile=p.profile AND lesson=p.lesson AND p.attempts>0 AND p.work->'interview' IS NOT NULL
 ORDER BY rev DESC LIMIT 1
) a ON true
WHERE p.profile=$1 ORDER BY p.updated DESC;
-- name: LessonProgress :one
SELECT * FROM training_progress WHERE profile=$1 AND lesson=$2;
-- name: TrainingLanguage :one
SELECT coalesce((SELECT work->>'language' FROM training_progress WHERE profile=$1 ORDER BY updated DESC LIMIT 1),'python')::text AS language;
-- name: LessonAttempts :many
SELECT * FROM training_attempts WHERE profile=$1 AND lesson=$2 ORDER BY rev DESC LIMIT 8;
-- name: StartLesson :one
INSERT INTO training_progress(profile,lesson,rev,work,in_progress,attempts,streak,days,due)
VALUES($1,$2,1,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING rev;
-- name: UpdateLesson :one
UPDATE training_progress SET rev=rev+1, work=$4, in_progress=$5, attempts=$6, streak=$7, days=$8,
 due=$9, updated=now() WHERE profile=$1 AND lesson=$2 AND rev=$3 RETURNING rev;
-- name: RecordAttempt :exec
INSERT INTO training_attempts(profile,lesson,rev,work,rating) VALUES($1,$2,$3,$4,$5);

-- name: LeetCodeStatuses :many
SELECT lesson,(work->>'status')::text AS status FROM leetcode_logs WHERE profile=$1;
-- name: LeetCodeLog :one
SELECT * FROM leetcode_logs WHERE profile=$1 AND lesson=$2;
-- name: NewLeetCodeLog :one
INSERT INTO leetcode_logs(profile,lesson,rev,work) VALUES($1,$2,1,$3)
ON CONFLICT DO NOTHING RETURNING rev;
-- name: UpdateLeetCodeLog :one
UPDATE leetcode_logs SET work=$4,rev=rev+1,updated=now()
WHERE profile=$1 AND lesson=$2 AND rev=$3 RETURNING rev;
