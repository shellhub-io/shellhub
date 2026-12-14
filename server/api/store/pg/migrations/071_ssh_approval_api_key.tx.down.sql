SET LOCAL lock_timeout = '60s';

--bun:split

DELETE FROM ssh_approvals WHERE kind = 'api-key';

--bun:split

ALTER TABLE ssh_approvals
    DROP COLUMN IF EXISTS api_key_id;
