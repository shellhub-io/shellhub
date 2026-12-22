SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE devices DROP COLUMN enrolled_at;
