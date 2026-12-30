SET LOCAL lock_timeout = '60s';

--bun:split

DROP TABLE container_activities;

--bun:split

DELETE FROM sessions WHERE serves_docker;

--bun:split

ALTER TABLE sessions DROP COLUMN serves_docker;
