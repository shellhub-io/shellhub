ALTER TABLE access_policies
    DROP COLUMN sandbox_id,
    DROP COLUMN origin;

--bun:split

DROP TABLE sandboxes;
