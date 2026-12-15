SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE sessions
    DROP COLUMN IF EXISTS client_name,
    DROP COLUMN IF EXISTS intent;
