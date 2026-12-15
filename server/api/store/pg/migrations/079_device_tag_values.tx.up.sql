ALTER TABLE device_tags
    ADD COLUMN value character varying,
    ADD COLUMN sort_key text COLLATE "C",
    ADD COLUMN source character varying NOT NULL DEFAULT 'user',
    ADD CONSTRAINT device_tags_source_check CHECK (source IN ('user', 'device')),
    ADD CONSTRAINT device_tags_sort_key_check CHECK ((value IS NULL) = (sort_key IS NULL));

--bun:split

CREATE INDEX device_tags_tag_id_sort_key ON device_tags USING btree (tag_id, sort_key, device_id);

--bun:split

DO $$ BEGIN
    CREATE EXTENSION IF NOT EXISTS pg_trgm;
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'skipping pg_trgm: %', SQLERRM;
END $$;

--bun:split

DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm') THEN
        CREATE INDEX device_tags_value_trgm ON device_tags USING gin (value gin_trgm_ops);
    END IF;
END $$;
