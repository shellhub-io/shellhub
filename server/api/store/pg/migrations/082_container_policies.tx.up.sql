SET LOCAL lock_timeout = '60s';

--bun:split

ALTER TABLE devices ADD COLUMN docker_engine boolean NOT NULL DEFAULT false;

--bun:split

CREATE TABLE container_policies (
    id uuid PRIMARY KEY,
    namespace_id uuid NOT NULL REFERENCES namespaces (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    name varchar NOT NULL,
    subject_type varchar NOT NULL,
    subject_user_id uuid,
    subject_roles membership_role[] NOT NULL DEFAULT '{}',
    subject_api_key_id uuid,
    all_devices boolean NOT NULL,
    source_ip text[] NOT NULL DEFAULT '{}',
    labels jsonb NOT NULL DEFAULT '{}',
    operations text[] NOT NULL DEFAULT '{}',
    host_access boolean NOT NULL DEFAULT false,
    CONSTRAINT container_policies_operations CHECK (operations <@ ARRAY['exec', 'operate', 'manage']),
    CONSTRAINT container_policies_subject_shape CHECK (
        (subject_type = 'user' AND subject_user_id IS NOT NULL AND cardinality(subject_roles) = 0 AND subject_api_key_id IS NULL)
        OR (subject_type = 'role' AND cardinality(subject_roles) > 0 AND subject_user_id IS NULL AND subject_api_key_id IS NULL)
        OR (subject_type = 'api-key' AND subject_api_key_id IS NOT NULL AND subject_user_id IS NULL AND cardinality(subject_roles) = 0)
        OR (subject_type = 'all-members' AND subject_user_id IS NULL AND cardinality(subject_roles) = 0 AND subject_api_key_id IS NULL)
    ),
    CONSTRAINT container_policies_subject_member_fkey
        FOREIGN KEY (subject_user_id, namespace_id) REFERENCES memberships (user_id, namespace_id) ON DELETE CASCADE,
    CONSTRAINT container_policies_subject_api_key_fkey
        FOREIGN KEY (subject_api_key_id, namespace_id) REFERENCES api_keys (id, namespace_id) ON DELETE CASCADE
);

--bun:split

CREATE INDEX container_policies_namespace_id ON container_policies (namespace_id);

--bun:split

CREATE TABLE container_policy_tags (
    container_policy_id uuid NOT NULL REFERENCES container_policies (id) ON DELETE CASCADE,
    tag_id uuid NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (container_policy_id, tag_id)
);

--bun:split

CREATE INDEX container_policy_tags_tag_id ON container_policy_tags (tag_id);
