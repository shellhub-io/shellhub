SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE devices
    ADD COLUMN IF NOT EXISTS tunnel_tls_group character varying(32) NOT NULL DEFAULT '';
