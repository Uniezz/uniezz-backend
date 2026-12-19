-- +goose Up
CREATE INDEX idx_chat_poll_votes_message_id_option_id_created_at ON chat_poll_votes (message_id, option_id, created_at DESC, id DESC);

-- +goose Down
DROP INDEX idx_chat_poll_votes_message_id_option_id_created_at;
