ALTER TABLE access_policy_tags ADD COLUMN value character varying;

--bun:split

ALTER TABLE public_key_tags ADD COLUMN value character varying;
