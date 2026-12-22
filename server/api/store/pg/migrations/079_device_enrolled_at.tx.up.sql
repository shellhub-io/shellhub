SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE devices ADD COLUMN enrolled_at timestamptz;
