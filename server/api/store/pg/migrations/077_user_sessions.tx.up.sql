SET LOCAL lock_timeout = '60s';

--bun:split

CREATE TABLE user_sessions (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    token_version integer NOT NULL,
    user_agent text DEFAULT '' NOT NULL,
    remote_ip text DEFAULT '' NOT NULL,
    impersonated boolean DEFAULT false NOT NULL,
    impersonated_by text DEFAULT '' NOT NULL,
    created_at timestamp with time zone NOT NULL,
    last_seen_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

--bun:split

CREATE INDEX user_sessions_user_id_idx ON user_sessions (user_id);

--bun:split

CREATE INDEX user_sessions_expires_at_idx ON user_sessions (expires_at);
