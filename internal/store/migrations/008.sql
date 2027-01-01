-- Matches are uniquely indexed by (search_id, opening). Current ranking
-- includes profile-specific signals and cannot use the original score index.
-- On a newly published search that index can also force a sort of all
-- matches on every 512-row cursor read, before statistics have caught up.
DROP INDEX ranked;

-- Earlier visits could lose their continuation when a Phenom page repeated
-- a featured job. Revisit those partial feeds after the normal cursor delay.
UPDATE crawl_boards SET due=greatest(checked+interval '1 hour',retry_after)
 WHERE alias_of IS NULL AND provider='phenom' AND observed>0 AND NOT complete AND next_offset=0
 AND report LIKE 'Read % of %' AND due>greatest(checked+interval '1 hour',retry_after);
