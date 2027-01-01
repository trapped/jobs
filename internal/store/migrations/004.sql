-- A partial read is still useful. Carry the next page and any provider
-- backoff across searches, crashes, deploys and different candidate profiles.
ALTER TABLE run_sources
 ADD COLUMN next_offset integer NOT NULL DEFAULT 0 CHECK(next_offset >= 0),
 ADD COLUMN retry_after timestamptz;
CREATE INDEX latest_source_check ON run_sources(source,checked DESC) WHERE checked IS NOT NULL;

-- Older Workday checks always started at zero. Retain the last full pages.
UPDATE run_sources SET next_offset=observed/20*20
WHERE source LIKE 'workday:%' AND NOT complete AND observed >= 20;
