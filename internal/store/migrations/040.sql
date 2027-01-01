-- The optional related problem has its own revision. Editing the log neither
-- changes the local exercise's draft nor counts toward independent recall.
CREATE TABLE leetcode_logs (
 profile text NOT NULL REFERENCES profiles(id),
 lesson text NOT NULL,
 rev integer NOT NULL CHECK (rev > 0),
 work jsonb NOT NULL,
 updated timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (profile,lesson)
);
