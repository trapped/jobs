-- Reuse the provider reader's vacancy checks for existing titles when the
-- rules change. A null cursor means the current rules reached the end.
ALTER TABLE crawl_control ADD COLUMN title_rules text NOT NULL DEFAULT '',
 ADD COLUMN title_cursor text;
