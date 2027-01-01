-- Profile revisions guard the import of profile data. Editing a CV does not
-- implicitly edit the candidate, invalidate applications or replace a PDF.
CREATE TABLE career_editions (
 profile text NOT NULL REFERENCES profiles(id),
 rev integer NOT NULL CHECK (rev > 0),
 draft jsonb NOT NULL,
 created timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (profile,rev)
);

-- A saved draft shares the lesson's revision counter with ratings, but
-- does not advance its schedule. Keep the work behind each rating.
CREATE TABLE training_progress (
 profile text NOT NULL REFERENCES profiles(id),
 lesson text NOT NULL,
 rev integer NOT NULL CHECK (rev > 0),
 work jsonb NOT NULL,
 in_progress boolean NOT NULL,
 attempts integer NOT NULL DEFAULT 0,
 streak integer NOT NULL DEFAULT 0,
 days integer NOT NULL DEFAULT 0,
 due timestamptz,
 updated timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (profile,lesson)
);
CREATE TABLE training_attempts (
 profile text NOT NULL,
 lesson text NOT NULL,
 rev integer NOT NULL,
 work jsonb NOT NULL,
 rating text NOT NULL CHECK (rating IN ('again','hard','good','easy')),
 recorded timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (profile,lesson,rev),
 FOREIGN KEY (profile,lesson) REFERENCES training_progress(profile,lesson)
);
