-- +goose Up
CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    key TEXT NOT NULL,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    permissions TEXT[] NOT NULL DEFAULT '{}' CHECK (permissions <@ ARRAY['reports', 'bans', 'verifications', 'housing', 'images', 'faq', 'courses', 'rewards', 'universities', 'audit', 'roles']::TEXT[]),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_roles_key ON roles (key);
CREATE UNIQUE INDEX uq_roles_name ON roles (lower(name));
CREATE INDEX idx_roles_created_at_id ON roles (created_at DESC, id DESC);

CREATE TRIGGER set_roles_updated_at
    BEFORE UPDATE ON roles
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

INSERT INTO roles (key, name, permissions, created_at) VALUES
    ('admin', 'Admin', ARRAY['reports', 'bans', 'verifications', 'housing', 'images', 'faq', 'courses', 'rewards', 'universities', 'audit', 'roles'], NOW() - INTERVAL '1 second'),
    ('moderator', 'Moderator', ARRAY['reports', 'bans', 'verifications', 'housing', 'images', 'faq'], NOW() - INTERVAL '2 seconds');

-- A student holds one role from now on; an admin who was also a moderator keeps admin, which already allowed everything.
DELETE FROM user_roles m
WHERE m.role = 'moderator'
  AND EXISTS (SELECT 1 FROM user_roles a WHERE a.user_id = m.user_id AND a.role = 'admin');

ALTER TABLE user_roles DROP CONSTRAINT user_roles_role_check;
ALTER TABLE user_roles ADD CONSTRAINT user_roles_role_fkey FOREIGN KEY (role) REFERENCES roles (key);
CREATE UNIQUE INDEX uq_user_roles_user_id ON user_roles (user_id);

-- +goose Down
DROP INDEX uq_user_roles_user_id;
ALTER TABLE user_roles DROP CONSTRAINT user_roles_role_fkey;
DELETE FROM user_roles WHERE role NOT IN ('moderator', 'admin');
ALTER TABLE user_roles ADD CONSTRAINT user_roles_role_check CHECK (role IN ('moderator', 'admin'));
DROP TABLE roles;
