-- +goose Up
CREATE TABLE chat_auto_groups (
    conversation_id UUID PRIMARY KEY REFERENCES chat_conversations(id) ON DELETE CASCADE,
    scope TEXT NOT NULL CHECK (scope IN ('everyone', 'city', 'university', 'programme')),
    key TEXT NOT NULL CHECK (char_length(key) <= 80),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_chat_auto_groups_scope_key UNIQUE (scope, key)
);

CREATE TABLE chat_auto_group_exits (
    conversation_id UUID NOT NULL REFERENCES chat_auto_groups(conversation_id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (conversation_id, user_id)
);

CREATE INDEX idx_chat_auto_group_exits_user_id ON chat_auto_group_exits (user_id);

-- +goose Down
DROP TABLE chat_auto_group_exits;
DROP TABLE chat_auto_groups;
