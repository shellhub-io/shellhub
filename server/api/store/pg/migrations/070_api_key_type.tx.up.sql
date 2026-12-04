SET LOCAL lock_timeout = '60s';

--bun:split

CREATE TYPE api_key_type AS ENUM ('api', 'mcp');

--bun:split

ALTER TABLE api_keys
    ADD COLUMN type api_key_type NOT NULL DEFAULT 'api';
