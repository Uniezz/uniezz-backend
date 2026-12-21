-- +goose Up
CREATE VIEW student_onboarding AS
SELECT u.id AS user_id, u.onboarded_at,
    EXISTS (SELECT 1 FROM profile_follows f WHERE f.follower_id = u.id)
        OR EXISTS (SELECT 1 FROM student_programmes p WHERE p.user_id = u.id) AS active
FROM users u
WHERE u.onboarded_at IS NOT NULL AND u.deleted_at IS NULL;

-- +goose Down
DROP VIEW student_onboarding;
