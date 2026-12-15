-- +goose Up
CREATE OR REPLACE VIEW profile_cards AS
SELECT u.id, u.first_name, u.last_name, u.university_id, u.avatar_media_id, p.programme_name, u.username
FROM users u
LEFT JOIN student_programmes p ON p.user_id = u.id AND p.is_primary
WHERE u.deleted_at IS NULL
  AND u.banned_at IS NULL
  AND u.onboarded_at IS NOT NULL
  AND (u.first_name IS NOT NULL OR u.last_name IS NOT NULL OR u.username IS NOT NULL);

-- +goose Down
DROP VIEW profile_cards;
CREATE VIEW profile_cards AS
SELECT u.id, u.first_name, u.last_name, u.university_id, u.avatar_media_id, p.programme_name
FROM users u
LEFT JOIN student_programmes p ON p.user_id = u.id AND p.is_primary
WHERE u.deleted_at IS NULL
  AND u.banned_at IS NULL
  AND u.onboarded_at IS NOT NULL
  AND u.first_name IS NOT NULL
  AND u.last_name IS NOT NULL;
