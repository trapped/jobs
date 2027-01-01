-- Preserve the leases of the two existing workers. Workday's long,
-- individually paced reads must not delay EURES and other paged boards.
CREATE TYPE crawl_kind AS ENUM ('catalog', 'paged', 'workday');
ALTER TABLE crawl_lanes RENAME COLUMN paged TO lane;
ALTER TABLE crawl_lanes ALTER COLUMN lane TYPE crawl_kind
 USING CASE WHEN lane THEN 'paged'::crawl_kind ELSE 'catalog'::crawl_kind END;
INSERT INTO crawl_lanes(lane) VALUES ('workday');
