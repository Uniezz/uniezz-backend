-- +goose Up
CREATE VIEW mutual_follows AS
SELECT f.follower_id AS user_id, f.followed_id AS other_id
FROM profile_follows f
JOIN profile_follows b ON b.follower_id = f.followed_id AND b.followed_id = f.follower_id;

-- +goose Down
DROP VIEW mutual_follows;
