-- +goose Up
CREATE INDEX idx_feed_post_likes_post_created
    ON feed_post_likes (post_id, created_at DESC, user_id DESC);

-- +goose Down
DROP INDEX idx_feed_post_likes_post_created;
