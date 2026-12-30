SET LOCAL lock_timeout = '60s';

--bun:split

CREATE TABLE containers (
    device_id varchar NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    id varchar NOT NULL,
    namespace_id uuid NOT NULL REFERENCES namespaces (id) ON DELETE CASCADE,
    name varchar NOT NULL,
    image varchar NOT NULL,
    state varchar NOT NULL,
    project varchar NOT NULL,
    service varchar NOT NULL,
    labels jsonb NOT NULL,
    host_hold varchar NOT NULL,
    exit_code integer NOT NULL,
    started_at timestamptz,
    finished_at timestamptz,
    PRIMARY KEY (device_id, id)
);

--bun:split

CREATE INDEX containers_namespace_name ON containers (namespace_id, project, name);

--bun:split

CREATE TABLE container_engines (
    device_id varchar PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
    namespace_id uuid NOT NULL REFERENCES namespaces (id) ON DELETE CASCADE,
    name varchar NOT NULL,
    version varchar NOT NULL,
    api_version varchar NOT NULL,
    os varchar NOT NULL,
    kernel varchar NOT NULL,
    arch varchar NOT NULL,
    storage_driver varchar NOT NULL,
    cpus integer NOT NULL,
    memory bigint NOT NULL,
    images integer NOT NULL
);

--bun:split

CREATE INDEX container_engines_namespace_id ON container_engines (namespace_id);
