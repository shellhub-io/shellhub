SET LOCAL lock_timeout = '60s';

--bun:split

DROP TABLE IF EXISTS oauth_refresh_tokens;

--bun:split

DROP TABLE IF EXISTS oauth_grant_namespaces;

--bun:split

DROP TABLE IF EXISTS oauth_grants;

--bun:split

DROP TABLE IF EXISTS oauth_clients;

--bun:split

CREATE TABLE oauth_clients (
    id text NOT NULL,
    name text DEFAULT '' NOT NULL,
    uri text DEFAULT '' NOT NULL,
    redirect_uris text[] DEFAULT '{}' NOT NULL,
    registered boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    allowed boolean DEFAULT false NOT NULL,
    resource text NOT NULL,
    built_in boolean DEFAULT false NOT NULL,
    PRIMARY KEY (id)
);

--bun:split

CREATE TABLE oauth_grants (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    client_id text NOT NULL,
    client_host text DEFAULT '' NOT NULL,
    machine text DEFAULT '' NOT NULL,
    machine_name text DEFAULT '' NOT NULL,
    signed_in_at timestamp with time zone NOT NULL,
    reauth_proof boolean DEFAULT false NOT NULL,
    token_version integer NOT NULL,
    created_at timestamp with time zone NOT NULL,
    last_used_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    PRIMARY KEY (id),
    UNIQUE (user_id, client_id, machine),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (client_id) REFERENCES oauth_clients(id) ON DELETE CASCADE
);

--bun:split

CREATE TABLE oauth_grant_namespaces (
    grant_id uuid NOT NULL,
    namespace_id uuid NOT NULL,
    PRIMARY KEY (grant_id, namespace_id),
    FOREIGN KEY (grant_id) REFERENCES oauth_grants(id) ON DELETE CASCADE,
    FOREIGN KEY (namespace_id) REFERENCES namespaces(id) ON DELETE CASCADE
);

--bun:split

CREATE TABLE oauth_refresh_tokens (
    digest text NOT NULL,
    grant_id uuid NOT NULL,
    successor_digest text,
    rotated_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    PRIMARY KEY (digest),
    FOREIGN KEY (grant_id) REFERENCES oauth_grants(id) ON DELETE CASCADE
);

--bun:split

CREATE INDEX oauth_refresh_tokens_grant_id_idx ON oauth_refresh_tokens (grant_id);

--bun:split

CREATE INDEX oauth_grants_client_id_idx ON oauth_grants (client_id);

--bun:split

CREATE INDEX oauth_grant_namespaces_namespace_id_idx ON oauth_grant_namespaces (namespace_id);

--bun:split

CREATE INDEX oauth_grants_expires_at_idx ON oauth_grants (expires_at);

--bun:split

ALTER TABLE ssh_identities ADD COLUMN oauth_grant_id uuid REFERENCES oauth_grants(id) ON DELETE CASCADE;

--bun:split

CREATE INDEX ssh_identities_oauth_grant_id_idx ON ssh_identities (oauth_grant_id);
