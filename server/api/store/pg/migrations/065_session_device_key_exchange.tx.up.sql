SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS device_key_exchange character varying(64) NOT NULL DEFAULT '';
