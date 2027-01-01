-- Initial Oracle imports had no site labels or end-date check. Refresh
-- just those unnamed discoveries through the ordinary paced reader. Keep
-- failed boards, active leases, continuation offsets and cooldowns intact.
UPDATE crawl_boards
 SET due=greatest(checked+interval '2 hours',retry_after)
 WHERE provider='oracle' AND name='' AND origin='discovery' AND alias_of IS NULL
 AND observed>0 AND verified IS NOT NULL AND failures=0 AND lease_until<=now()
 AND due>greatest(checked+interval '2 hours',retry_after);
