-- +goose Up
-- Profiles show only the built-in roles as badges; a role an admin creates stays internal.
CREATE OR REPLACE VIEW staff_roles AS
SELECT user_id, role, created_at
FROM user_roles
WHERE role IN ('moderator', 'admin');

-- +goose Down
CREATE OR REPLACE VIEW staff_roles AS
SELECT user_id, role, created_at
FROM user_roles;
