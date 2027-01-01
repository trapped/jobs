-- A public Oracle site name is not necessarily a requisition site number.
-- Former vanity URLs, plus numeric handles observed redirecting elsewhere
-- or to the provider's 404, did not establish which site owned the rows.
-- Retain all postings, saved stages and history. Revisit them through the
-- paced queue without carrying a tenant-wide cursor into a regional feed.
UPDATE crawl_boards
 SET verified=NULL,complete=false,observed=0,added=0,
     next_offset=0,scan_started=NULL,scan_ids=NULL,scan_total=0,
     due=CASE WHEN failures=0 THEN greatest(least(due,now()),retry_after) ELSE due END,
     retry_requested=retry_requested OR failures=0,
     report=CASE WHEN failures=0 THEN 'Checking the site number on the public Oracle board.' ELSE report END
 WHERE provider='oracle' AND alias_of IS NULL AND (verified IS NOT NULL OR observed>0 OR next_offset>0)
 AND (slug !~ '\.CX(_[1-9][0-9]*)?$' OR slug IN (
   'eduu.fa.us2.CX','eeho.fa.us2.CX_1','eevd.fa.us6.CX_1','efzu.fa.em2.CX_1',
   'ekkk.fa.us6.CX','ekpl.fa.us6.CX','evac.fa.us2.CX','fa-eoic-saasfaprod1.fa.ocs.CX',
   'hbap.fa.us1.CX','iawmqy.fa.ocs.CX'));

-- A small set of source keys keeps the catalog, matches and counts in
-- agreement immediately, without rewriting thousands of large listings.
CREATE VIEW unconfirmed_oracle AS
 SELECT source FROM crawl_boards WHERE provider='oracle' AND (alias_of IS NOT NULL OR verified IS NULL);

CREATE INDEX board_aliases ON crawl_boards(alias_of) WHERE alias_of IS NOT NULL;
UPDATE catalog_totals SET visible=0,employers='{}',valid_until='-infinity'
 WHERE source IN (SELECT source FROM unconfirmed_oracle);

CREATE OR REPLACE VIEW catalog_openings AS
 SELECT id,rev,listing,quality,first_seen,last_seen,source,closed,title_terms,match_terms,
  (quality=3 AND NOT closed AND NOT unlisted AND last_seen>=now()-interval '14 days'
   AND (expires IS NULL OR expires >= (now() AT TIME ZONE 'UTC')::date)
   AND (source IN (SELECT source FROM unconfirmed_oracle)) IS NOT TRUE
   AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs')) AS available,
  company_text,location_text
 FROM openings WHERE source<>'web' AND quality>=2;

CREATE OR REPLACE VIEW current_cards AS
 SELECT id,source,first_seen,title_terms,title,company,location,areas,
        least(last_seen+interval '14 days', (expires+1)::timestamp AT TIME ZONE 'UTC')::timestamptz AS valid_until
 FROM catalog_cards
 WHERE source<>'web' AND quality=3 AND NOT closed AND NOT unlisted
  AND last_seen>=now()-interval '14 days'
  AND (expires IS NULL OR expires >= (now() AT TIME ZONE 'UTC')::date)
  AND (source IN (SELECT source FROM unconfirmed_oracle)) IS NOT TRUE
  AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs');
