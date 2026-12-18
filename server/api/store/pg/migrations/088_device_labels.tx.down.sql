DELETE FROM device_tags WHERE source = 'device';

--bun:split

DELETE FROM tags WHERE system AND starts_with(name, 'device.shellhub.io/');

--bun:split

DROP TRIGGER device_tags_refuse_system ON device_tags;

--bun:split

DROP FUNCTION refuse_device_tag_attachment();

--bun:split

CREATE TRIGGER device_tags_refuse_system BEFORE INSERT OR UPDATE OF tag_id ON device_tags
    FOR EACH ROW EXECUTE FUNCTION refuse_system_tag_attachment();
