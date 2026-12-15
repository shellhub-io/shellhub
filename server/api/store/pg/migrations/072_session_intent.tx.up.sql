SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE sessions
    ADD COLUMN intent TEXT NOT NULL DEFAULT '',
    ADD COLUMN client_name TEXT NOT NULL DEFAULT '';
