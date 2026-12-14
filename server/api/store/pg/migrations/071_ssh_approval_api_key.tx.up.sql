SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE ssh_approvals
    ADD COLUMN api_key_id uuid;

--bun:split

ALTER TABLE ssh_approvals
    ADD CONSTRAINT ssh_approvals_api_key_id_fkey
    FOREIGN KEY (api_key_id, namespace_id)
    REFERENCES api_keys (id, namespace_id) ON DELETE CASCADE;
