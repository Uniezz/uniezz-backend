-- +goose Up
SET LOCAL lock_timeout = '3s';

ALTER TABLE chat_conversations
    ADD COLUMN avatar_media_id UUID REFERENCES media(id) ON DELETE SET NULL,
    ADD COLUMN description TEXT CHECK (char_length(description) BETWEEN 1 AND 500),
    ADD CONSTRAINT chat_conversations_group_profile_check CHECK (
        kind = 'group' OR (avatar_media_id IS NULL AND description IS NULL)
    );

CREATE INDEX idx_chat_conversations_avatar_media_id
    ON chat_conversations (avatar_media_id) WHERE avatar_media_id IS NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '3s';

DROP INDEX idx_chat_conversations_avatar_media_id;

ALTER TABLE chat_conversations
    DROP CONSTRAINT chat_conversations_group_profile_check,
    DROP COLUMN description,
    DROP COLUMN avatar_media_id;
