-- +goose Up
ALTER TABLE roles DROP CONSTRAINT roles_permissions_check;
ALTER TABLE roles ADD CONSTRAINT roles_permissions_check
    CHECK (permissions <@ ARRAY['reports', 'bans', 'verifications', 'housing', 'images', 'faq', 'courses', 'rewards', 'universities', 'audit', 'roles', 'campaigns', 'meetups']::TEXT[]);

-- +goose Down
UPDATE roles SET permissions = array_remove(permissions, 'meetups');
ALTER TABLE roles DROP CONSTRAINT roles_permissions_check;
ALTER TABLE roles ADD CONSTRAINT roles_permissions_check
    CHECK (permissions <@ ARRAY['reports', 'bans', 'verifications', 'housing', 'images', 'faq', 'courses', 'rewards', 'universities', 'audit', 'roles', 'campaigns']::TEXT[]);
