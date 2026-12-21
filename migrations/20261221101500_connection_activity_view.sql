-- +goose Up
CREATE VIEW connection_activity AS
SELECT viewer_id AS user_id
FROM connection_actions;

-- +goose Down
DROP VIEW connection_activity;
