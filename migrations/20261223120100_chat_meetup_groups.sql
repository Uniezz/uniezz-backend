-- +goose Up
ALTER TABLE chat_auto_groups
    DROP CONSTRAINT chat_auto_groups_scope_check,
    ADD CONSTRAINT chat_auto_groups_scope_check CHECK (scope IN ('everyone', 'university', 'programme', 'meetup'));

-- +goose Down
DELETE FROM chat_conversations
WHERE id IN (SELECT conversation_id FROM chat_auto_groups WHERE scope = 'meetup');

ALTER TABLE chat_auto_groups
    DROP CONSTRAINT chat_auto_groups_scope_check,
    ADD CONSTRAINT chat_auto_groups_scope_check CHECK (scope IN ('everyone', 'university', 'programme'));
