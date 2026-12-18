CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_identifier_idx ON devices (namespace_id, identifier, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_os_version_sort_idx ON devices (namespace_id, os_version_sort, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_arch_idx ON devices (namespace_id, arch, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_platform_idx ON devices (namespace_id, platform, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_version_sort_idx ON devices (namespace_id, version_sort, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_status_idx ON devices (namespace_id, status, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_ephemeral_idx ON devices (namespace_id, ephemeral, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_provisioning_key_idx ON devices (namespace_id, provisioning_key_id, id);

--bun:split

CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_namespace_owner_id_idx ON devices (namespace_id, owner_id, id);
