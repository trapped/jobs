-- Historical provider references are data, never proof of a live vacancy.
-- Hints cannot register a board or create a posting.
CREATE TABLE posting_hints (
 source text NOT NULL CHECK (length(source) BETWEEN 1 AND 512),
 native_id text NOT NULL CHECK (length(native_id) BETWEEN 1 AND 256),
 PRIMARY KEY (source,native_id)
);
