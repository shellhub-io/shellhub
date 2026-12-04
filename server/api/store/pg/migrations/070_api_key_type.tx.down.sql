SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE api_keys
    DROP COLUMN IF EXISTS type;

--bun:split

DROP TYPE IF EXISTS api_key_type;
