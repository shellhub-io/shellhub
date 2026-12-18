DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM access_policy_tags WHERE value IS NOT NULL)
        OR EXISTS (SELECT 1 FROM public_key_tags WHERE value IS NOT NULL) THEN
        RAISE EXCEPTION 'an access policy or a public key selects devices by a tag value; remove the value before rolling back, since dropping it would widen the rule to every value';
    END IF;
END $$;

--bun:split

ALTER TABLE public_key_tags DROP COLUMN value;

--bun:split

ALTER TABLE access_policy_tags DROP COLUMN value;
