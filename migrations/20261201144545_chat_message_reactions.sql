-- +goose Up
CREATE TABLE chat_message_reactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    message_id UUID NOT NULL REFERENCES chat_messages(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    emoji TEXT NOT NULL CHECK (emoji IN ('👍', '👎', '❤️', '🔥', '😂', '😮', '😢', '🙏', '👏', '🎉', '🤔', '💯')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_chat_message_reactions_user ON chat_message_reactions (message_id, user_id);
CREATE INDEX idx_chat_message_reactions_message_id_updated_at ON chat_message_reactions (message_id, updated_at DESC, id DESC);
CREATE INDEX idx_chat_message_reactions_user_id ON chat_message_reactions (user_id);

CREATE TRIGGER set_chat_message_reactions_updated_at
BEFORE UPDATE ON chat_message_reactions
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

-- +goose Down
DROP TABLE chat_message_reactions;
