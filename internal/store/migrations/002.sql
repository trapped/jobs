-- Keep retries bound to the exact input. Scheduled runs do not have a client key.
ALTER TABLE runs ADD COLUMN request_hash text NOT NULL DEFAULT '';

-- Normalization uses the same Unicode folding as the Go matcher.
ALTER TABLE openings ADD COLUMN title_terms text NOT NULL DEFAULT '';
ALTER TABLE openings ADD COLUMN match_terms text NOT NULL DEFAULT '';
UPDATE openings SET title_terms=lower(listing->>'title'),
 match_terms=lower((listing->>'title') || ' ' || (listing->>'description'));
DROP INDEX searchable;
CREATE INDEX searchable ON openings USING gin (to_tsvector('simple', match_terms));
CREATE INDEX posting_url ON postings USING hash(url);
