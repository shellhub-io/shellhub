ALTER TABLE systems ADD COLUMN authentication_saml_name character varying(64) DEFAULT 'SAML' NOT NULL;
