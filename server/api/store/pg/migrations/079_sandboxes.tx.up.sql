CREATE TABLE sandboxes (
    id uuid NOT NULL,
    namespace_id uuid NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    name character varying NOT NULL,
    writable text[] NOT NULL DEFAULT '{}'::text[],
    masked text[] NOT NULL DEFAULT '{}'::text[],
    network_mode character varying NOT NULL DEFAULT 'none',
    network_ports bigint[] NOT NULL DEFAULT '{}'::bigint[],
    unix_sockets boolean NOT NULL DEFAULT false,
    port_forwarding boolean NOT NULL DEFAULT false,
    required boolean NOT NULL DEFAULT false,
    cpu_percent integer NOT NULL DEFAULT 0,
    memory_bytes bigint NOT NULL DEFAULT 0,
    tasks integer NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    FOREIGN KEY (namespace_id) REFERENCES namespaces(id) ON DELETE CASCADE,
    CONSTRAINT sandboxes_namespace_id_name_key UNIQUE (namespace_id, name)
);

--bun:split

ALTER TABLE access_policies
    ADD COLUMN origin character varying NOT NULL DEFAULT 'any';

--bun:split

ALTER TABLE access_policies
    ADD COLUMN sandbox_id uuid,
    ADD CONSTRAINT access_policies_sandbox_id_fkey FOREIGN KEY (sandbox_id) REFERENCES sandboxes(id);

--bun:split

CREATE INDEX access_policies_sandbox_id ON access_policies USING btree (sandbox_id);

--bun:split

INSERT INTO sandboxes
    (id, namespace_id, created_at, updated_at, name, unix_sockets, required, cpu_percent, memory_bytes, tasks)
SELECT gen_random_uuid(), namespaces.id, now(), now(), factory.name, factory.unix_sockets, true,
    factory.cpu_percent, factory.memory_bytes, factory.tasks
FROM namespaces
CROSS JOIN (VALUES
    ('Read only', false, 25, 134217728, 128),
    ('Local diagnostics', true, 25, 134217728, 128),
    ('Service operation', true, 50, 268435456, 256)
) AS factory (name, unix_sockets, cpu_percent, memory_bytes, tasks);
