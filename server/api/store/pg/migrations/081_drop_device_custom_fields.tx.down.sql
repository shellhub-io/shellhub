ALTER TABLE devices ADD COLUMN custom_fields jsonb NOT NULL DEFAULT '{}';

--bun:split

UPDATE devices
SET custom_fields = valued.fields
FROM (
    SELECT dt.device_id, jsonb_object_agg(t.name, dt.value) AS fields
    FROM device_tags dt
    JOIN tags t ON t.id = dt.tag_id
    WHERE dt.value IS NOT NULL
    GROUP BY dt.device_id
) AS valued
WHERE devices.id = valued.device_id;
