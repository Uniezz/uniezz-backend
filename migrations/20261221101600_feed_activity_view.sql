-- +goose Up
CREATE VIEW feed_activity AS
SELECT user_id FROM feed_post_likes
UNION ALL
SELECT author_id FROM feed_comments;

-- +goose Down
DROP VIEW feed_activity;
