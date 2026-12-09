-- +goose Up
CREATE OR REPLACE VIEW public_profiles AS
SELECT u.id, u.first_name, u.last_name, u.university_id, u.avatar_media_id, u.name_search, u.created_at,
    ARRAY(SELECT s.role FROM staff_roles s WHERE s.user_id = u.id ORDER BY s.role) AS roles
FROM users u
WHERE u.deleted_at IS NULL;

-- +goose Down
DROP VIEW public_profiles;
CREATE VIEW public_profiles AS
SELECT id, first_name, last_name, university_id, avatar_media_id, name_search, created_at
FROM users
WHERE deleted_at IS NULL;
