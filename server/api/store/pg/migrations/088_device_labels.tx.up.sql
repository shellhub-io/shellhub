DROP TRIGGER device_tags_refuse_system ON device_tags;

--bun:split

CREATE FUNCTION refuse_device_tag_attachment() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    label boolean;
    system_tag boolean;
BEGIN
    SELECT tags.system, tags.system AND starts_with(tags.name, 'device.shellhub.io/')
    INTO system_tag, label
    FROM tags WHERE id = NEW.tag_id;

    IF NEW.source = 'device' AND NOT COALESCE(label, false) THEN
        RAISE EXCEPTION 'tag % is not a device label, so a device cannot report it', NEW.tag_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'system_tag_read_only';
    END IF;

    IF NEW.source <> 'device' AND COALESCE(system_tag, false) THEN
        RAISE EXCEPTION 'tag % is a system tag and cannot be attached', NEW.tag_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'system_tag_read_only';
    END IF;

    RETURN NEW;
END;
$$;

--bun:split

CREATE TRIGGER device_tags_refuse_system BEFORE INSERT OR UPDATE OF tag_id, source ON device_tags
    FOR EACH ROW EXECUTE FUNCTION refuse_device_tag_attachment();
