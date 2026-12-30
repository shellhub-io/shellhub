SET LOCAL lock_timeout = '60s';

--bun:split

DROP TABLE container_policy_tags;

--bun:split

DROP TABLE container_policies;

--bun:split

ALTER TABLE devices DROP COLUMN docker_engine;
