ALTER TABLE tags ADD COLUMN system boolean NOT NULL DEFAULT false;

--bun:split

ALTER TABLE devices
    ADD COLUMN os_version character varying,
    ADD COLUMN os_version_sort text COLLATE "C",
    ADD COLUMN version_sort text COLLATE "C";

--bun:split

INSERT INTO tags (id, namespace_id, name, system, created_at, updated_at)
SELECT gen_random_uuid(), namespaces.id, system_tag.name, true, now(), now()
FROM namespaces
CROSS JOIN (VALUES
    ('shellhub.io/os'),
    ('shellhub.io/os-version'),
    ('shellhub.io/arch'),
    ('shellhub.io/platform'),
    ('shellhub.io/agent-version'),
    ('shellhub.io/status'),
    ('shellhub.io/ephemeral'),
    ('shellhub.io/provisioning-key'),
    ('shellhub.io/owner')
) AS system_tag(name)
ON CONFLICT (namespace_id, name) DO NOTHING;

--bun:split

CREATE FUNCTION refuse_system_tag_attachment() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM tags WHERE id = NEW.tag_id AND system) THEN
        RAISE EXCEPTION 'tag % is a system tag and cannot be attached', NEW.tag_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'system_tag_read_only';
    END IF;

    RETURN NEW;
END;
$$;

--bun:split

CREATE TRIGGER device_tags_refuse_system BEFORE INSERT OR UPDATE OF tag_id ON device_tags
    FOR EACH ROW EXECUTE FUNCTION refuse_system_tag_attachment();

--bun:split

CREATE TRIGGER public_key_tags_refuse_system BEFORE INSERT OR UPDATE OF tag_id ON public_key_tags
    FOR EACH ROW EXECUTE FUNCTION refuse_system_tag_attachment();

--bun:split

CREATE TRIGGER access_policy_tags_refuse_system BEFORE INSERT OR UPDATE OF tag_id ON access_policy_tags
    FOR EACH ROW EXECUTE FUNCTION refuse_system_tag_attachment();

--bun:split

CREATE TRIGGER provisioning_key_tags_refuse_system BEFORE INSERT OR UPDATE OF tag_id ON provisioning_key_tags
    FOR EACH ROW EXECUTE FUNCTION refuse_system_tag_attachment();

--bun:split

CREATE FUNCTION refuse_system_tag_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.system <> NEW.system OR (OLD.system AND OLD.name <> NEW.name) THEN
        RAISE EXCEPTION 'tag % is a system tag and cannot be renamed', OLD.name
            USING ERRCODE = 'check_violation', CONSTRAINT = 'system_tag_read_only';
    END IF;

    RETURN NEW;
END;
$$;

--bun:split

CREATE TRIGGER tags_refuse_system_change BEFORE UPDATE OF name, system ON tags
    FOR EACH ROW EXECUTE FUNCTION refuse_system_tag_change();
