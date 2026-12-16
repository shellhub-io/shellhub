ALTER TABLE ssh_identities DROP COLUMN oauth_grant_id;

--bun:split

DROP TABLE oauth_refresh_tokens;

--bun:split

DROP TABLE oauth_grant_namespaces;

--bun:split

DROP TABLE oauth_grants;

--bun:split

DROP TABLE oauth_clients;
