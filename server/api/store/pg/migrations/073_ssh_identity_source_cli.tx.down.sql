UPDATE ssh_identities SET source = 'manual' WHERE source = 'cli';
ALTER TABLE ssh_identities DROP CONSTRAINT ssh_identities_source_check;
ALTER TABLE ssh_identities ADD CONSTRAINT ssh_identities_source_check CHECK (source IN ('manual', 'browser', 'approval'));
