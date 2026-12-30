SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE sessions ADD COLUMN serves_docker boolean NOT NULL DEFAULT false;

--bun:split

CREATE TABLE container_activities (
    id uuid PRIMARY KEY,
    namespace_id uuid NOT NULL REFERENCES namespaces (id) ON DELETE CASCADE,
    started_at timestamptz NOT NULL,
    ended_at timestamptz,
    principal_kind varchar NOT NULL,
    principal_id varchar NOT NULL,
    ip_address varchar NOT NULL,
    device_uid varchar NOT NULL,
    device_name varchar NOT NULL,
    container_id varchar NOT NULL DEFAULT '',
    container_name varchar NOT NULL DEFAULT '',
    operation varchar NOT NULL DEFAULT '',
    action varchar NOT NULL,
    target varchar NOT NULL DEFAULT '',
    outcome varchar NOT NULL,
    command text NOT NULL DEFAULT '',
    command_cut boolean NOT NULL DEFAULT false,
    exec_id varchar,
    refusal varchar NOT NULL DEFAULT ''
);

--bun:split

CREATE INDEX container_activities_namespace_started ON container_activities (namespace_id, started_at DESC, id);

--bun:split

CREATE INDEX container_activities_started ON container_activities (started_at);

--bun:split

CREATE UNIQUE INDEX container_activities_exec
    ON container_activities (namespace_id, device_uid, exec_id, principal_kind, principal_id);
