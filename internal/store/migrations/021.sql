-- EURES is a rolling search service. One leased board rotates through
-- public topics. Each has an independent cursor, including across deploys.
CREATE TABLE eures_topics (
 id serial PRIMARY KEY,
 field text NOT NULL CHECK (field IN ('latest','title','employer')),
 term text NOT NULL CHECK (length(term)<=70 AND (field='latest')=(term='')),
 page integer NOT NULL DEFAULT 1 CHECK (page BETWEEN 1 AND 100),
 total integer NOT NULL DEFAULT 0,
 checked timestamptz,
 due timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX eures_unique_topic ON eures_topics(field,lower(term));

-- Only a generic recent-offers cursor. Add terms explicitly in the workspace.
INSERT INTO eures_topics(field,term) VALUES ('latest','');

-- A failed validation must not refresh last_seen or keep a malformed
-- vacancy permanently at the front of the recheck queue.
ALTER TABLE postings ADD COLUMN inspected timestamptz;
CREATE INDEX eures_recheck ON postings(greatest(last_seen,inspected),native_id)
 WHERE source='eures:portal' AND missing<2;
