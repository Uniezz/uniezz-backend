-- +goose Up
ALTER TABLE chat_messages
    ADD COLUMN reply_to_id UUID REFERENCES chat_messages(id) ON DELETE SET NULL,
    ADD COLUMN forward_of_id UUID REFERENCES chat_messages(id) ON DELETE SET NULL,
    ADD COLUMN forward_sender_id UUID REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX idx_chat_messages_reply_to_id ON chat_messages (reply_to_id) WHERE reply_to_id IS NOT NULL;
CREATE INDEX idx_chat_messages_forward_of_id ON chat_messages (forward_of_id) WHERE forward_of_id IS NOT NULL;
CREATE INDEX idx_chat_messages_forward_sender_id ON chat_messages (forward_sender_id) WHERE forward_sender_id IS NOT NULL;

ALTER TABLE chat_members ADD COLUMN cleared_seq BIGINT CHECK (cleared_seq >= 0);

ALTER TABLE chat_settings ADD COLUMN last_seen_visible BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE chat_last_seen (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE chat_last_seen;

ALTER TABLE chat_settings DROP COLUMN last_seen_visible;

ALTER TABLE chat_members DROP COLUMN cleared_seq;

DROP INDEX idx_chat_messages_forward_sender_id;
DROP INDEX idx_chat_messages_forward_of_id;
DROP INDEX idx_chat_messages_reply_to_id;

ALTER TABLE chat_messages
    DROP COLUMN forward_sender_id,
    DROP COLUMN forward_of_id,
    DROP COLUMN reply_to_id;
