SET LOCAL lock_timeout = '60s';

--bun:split

UPDATE devices
SET ephemeral = TRUE,
    ephemeral_timeout = 1,
    disconnected_at = GREATEST(now(), status_updated_at + interval '1 second')
WHERE platform = 'connector';
