DROP INDEX CONCURRENTLY IF EXISTS sessions_namespace_username_idx;

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS sessions_namespace_username_idx
    ON sessions (namespace_id, username);
