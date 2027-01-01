-- A board can publish summaries separately from its full job pages.
-- Remember the exact summary behind an enriched revision. No table scan
-- or rewrite on startup. Board observations gradually populate the queue.
ALTER TABLE openings ADD COLUMN summary_digest bytea;

CREATE TABLE description_reads (
 opening text PRIMARY KEY REFERENCES openings(id) ON DELETE CASCADE,
 source text NOT NULL REFERENCES crawl_boards(source) ON DELETE CASCADE,
 rev integer NOT NULL,
 priority boolean NOT NULL DEFAULT false,
 requested boolean NOT NULL DEFAULT false,
 due timestamptz NOT NULL DEFAULT now(),
 checked timestamptz,
 failures integer NOT NULL DEFAULT 0
);
CREATE INDEX description_due ON description_reads(source,requested DESC,priority DESC,due,opening);

-- Advance one published saved search at a time in the background. A null
-- cursor means the run is complete. A new run starts at the beginning.
CREATE TABLE description_progress (
 search_id text PRIMARY KEY REFERENCES searches(id) ON DELETE CASCADE,
 run_id text NOT NULL,
 after_id text,
 checked timestamptz NOT NULL DEFAULT now()
);
