-- +goose Up
CREATE VIEW student_affiliations AS
SELECT id AS user_id, university_id
FROM users
WHERE onboarded_at IS NOT NULL AND deleted_at IS NULL AND banned_at IS NULL;

CREATE VIEW student_catalogue_programmes AS
SELECT sp.user_id, sp.programme_id
FROM student_programmes sp
JOIN users u ON u.id = sp.user_id
WHERE sp.programme_id IS NOT NULL AND u.onboarded_at IS NOT NULL AND u.deleted_at IS NULL AND u.banned_at IS NULL;

-- +goose Down
DROP VIEW student_catalogue_programmes;
DROP VIEW student_affiliations;
