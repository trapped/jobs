-- Match the stable sort and the static part of catalog_openings.available.
-- The 14-day freshness check is evaluated at read time from the index.
CREATE INDEX visible_by_arrival ON openings(first_seen DESC,id) INCLUDE (last_seen)
 WHERE quality=3 AND NOT closed AND source<>'web'
 AND title_terms NOT IN ('general application','talent pool','open application','join our team','careers','job','jobs');
