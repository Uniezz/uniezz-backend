-- +goose Up
CREATE VIEW student_follows AS
SELECT follower_id, followed_id
FROM profile_follows;

-- +goose Down
DROP VIEW student_follows;
