-- +goose Up
CREATE VIEW study_activity AS
SELECT user_id FROM course_ratings
UNION ALL
SELECT user_id FROM professor_ratings;

-- +goose Down
DROP VIEW study_activity;
