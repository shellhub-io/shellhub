DROP TRIGGER IF EXISTS tags_refuse_system_change ON tags;

--bun:split

DROP FUNCTION IF EXISTS refuse_system_tag_change();

--bun:split

DROP TRIGGER IF EXISTS provisioning_key_tags_refuse_system ON provisioning_key_tags;

--bun:split

DROP TRIGGER IF EXISTS access_policy_tags_refuse_system ON access_policy_tags;

--bun:split

DROP TRIGGER IF EXISTS public_key_tags_refuse_system ON public_key_tags;

--bun:split

DROP TRIGGER IF EXISTS device_tags_refuse_system ON device_tags;

--bun:split

DROP FUNCTION IF EXISTS refuse_system_tag_attachment();

--bun:split

DELETE FROM tags WHERE system;

--bun:split

ALTER TABLE devices
    DROP COLUMN version_sort,
    DROP COLUMN os_version_sort,
    DROP COLUMN os_version;

--bun:split

ALTER TABLE tags DROP COLUMN system;
