DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_owner_id_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_provisioning_key_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_ephemeral_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_status_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_version_sort_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_platform_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_arch_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_os_version_sort_idx;

--bun:split

DROP INDEX CONCURRENTLY IF EXISTS devices_namespace_identifier_idx;

