-- +goose Up
CREATE VIEW chat_activity AS
SELECT sender_id AS user_id
FROM chat_messages
WHERE kind <> 'system';

-- +goose Down
DROP VIEW chat_activity;
