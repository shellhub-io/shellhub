DROP INDEX IF EXISTS device_tags_value_trgm;

--bun:split

DROP INDEX IF EXISTS device_tags_tag_id_sort_key;

--bun:split

ALTER TABLE device_tags
    DROP CONSTRAINT device_tags_sort_key_check,
    DROP CONSTRAINT device_tags_source_check,
    DROP COLUMN source,
    DROP COLUMN sort_key,
    DROP COLUMN value;
