CREATE TABLE profiles (
 id text PRIMARY KEY, rev integer NOT NULL DEFAULT 1,
 candidate jsonb NOT NULL, archived boolean NOT NULL DEFAULT false
);

CREATE TABLE documents (
 id text PRIMARY KEY, profile text NOT NULL REFERENCES profiles(id),
 name text NOT NULL, digest text NOT NULL, content bytea NOT NULL,
 created timestamptz NOT NULL DEFAULT now(), UNIQUE(profile,digest)
);

CREATE TABLE searches (
 id text PRIMARY KEY, rev integer NOT NULL DEFAULT 1,
 criteria jsonb NOT NULL, pinned boolean NOT NULL, archived boolean NOT NULL DEFAULT false,
 active_run text NOT NULL DEFAULT '', updated timestamptz NOT NULL DEFAULT now(),
 due timestamptz NOT NULL DEFAULT 'infinity'
);

-- Searches use public terms. Personal ranking is always computed
-- against the currently selected profile, never stored in the shared catalog.
CREATE TABLE runs (
 id text PRIMARY KEY, search_id text NOT NULL REFERENCES searches(id), search_rev integer NOT NULL,
 status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','done','partial','failed','cancelled')),
 started timestamptz NOT NULL DEFAULT now(), finished timestamptz,
 report text NOT NULL DEFAULT '', found integer NOT NULL DEFAULT 0
);
CREATE INDEX recent_runs ON runs(started DESC);
CREATE UNIQUE INDEX one_live_search ON runs(search_id) WHERE status IN ('queued','running');

CREATE TABLE openings (
 id text PRIMARY KEY, rev integer NOT NULL DEFAULT 1,
 listing jsonb NOT NULL, quality integer NOT NULL,
 first_seen timestamptz NOT NULL DEFAULT now(), last_seen timestamptz NOT NULL DEFAULT now(),
 source text NOT NULL, closed boolean NOT NULL DEFAULT false
);
CREATE INDEX by_recency ON openings(last_seen DESC,id);
CREATE INDEX searchable ON openings USING gin (to_tsvector('simple', listing->>'title' || ' ' || (listing->>'company') || ' ' || (listing->>'description')));

CREATE TABLE postings (
 source text NOT NULL, native_id text NOT NULL, opening text NOT NULL REFERENCES openings(id),
 url text NOT NULL, last_seen timestamptz NOT NULL DEFAULT now(), missing integer NOT NULL DEFAULT 0,
 PRIMARY KEY(source,native_id)
);
CREATE INDEX ads_for_role ON postings(opening);
CREATE TABLE revisions (
 opening text NOT NULL REFERENCES openings(id), rev integer NOT NULL, listing jsonb NOT NULL,
 observed timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(opening,rev)
);
CREATE TABLE matches (
 search_id text NOT NULL REFERENCES searches(id), search_rev integer NOT NULL,
 opening text NOT NULL REFERENCES openings(id), opening_rev integer NOT NULL, fit jsonb NOT NULL,
 PRIMARY KEY(search_id,opening)
);
CREATE INDEX ranked ON matches(search_id,search_rev,((fit->>'score')::integer) DESC);

CREATE TABLE applications (
 profile text NOT NULL REFERENCES profiles(id), opening text NOT NULL REFERENCES openings(id),
 rev integer NOT NULL DEFAULT 1,
 stage text NOT NULL CHECK (stage IN ('saved','preparing','applied','interview','offer','rejected','withdrawn','dismissed')),
 notes text NOT NULL DEFAULT '', follow_up text NOT NULL DEFAULT '', next_action text NOT NULL DEFAULT '',
 packet jsonb NOT NULL, approved boolean NOT NULL DEFAULT false,
 profile_rev integer NOT NULL, opening_rev integer NOT NULL, updated timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(profile,opening)
);
CREATE TABLE events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 profile text NOT NULL, opening text NOT NULL, event text NOT NULL, detail text NOT NULL,
 recorded timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(profile,opening) REFERENCES applications(profile,opening)
);
CREATE INDEX app_events ON events(profile,opening,id DESC);

CREATE TABLE calls (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 recorded timestamptz NOT NULL DEFAULT now(),
 route text NOT NULL, model text NOT NULL, outcome text NOT NULL,
 latency integer NOT NULL, input_tokens integer NOT NULL, cached integer NOT NULL, output_tokens integer NOT NULL
);

-- Inputs to workflow steps consist only of immutable IDs and version numbers.
CREATE TABLE run_sources (
 run_id text NOT NULL REFERENCES runs(id), source text NOT NULL, report text NOT NULL,
 PRIMARY KEY(run_id,source)
);
CREATE TABLE run_items (
 run_id text NOT NULL REFERENCES runs(id), opening text NOT NULL REFERENCES openings(id),
 PRIMARY KEY(run_id,opening)
);
CREATE TABLE decisions (
 fingerprint text PRIMARY KEY, route text NOT NULL, choice text NOT NULL, at timestamptz NOT NULL DEFAULT now()
);
