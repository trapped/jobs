-- Keep a requested retry in the existing lane until its next observation
-- commits. Starting a worker, a deployment or a crash cannot lose the request.
ALTER TABLE crawl_boards ADD COLUMN retry_requested boolean NOT NULL DEFAULT false;
