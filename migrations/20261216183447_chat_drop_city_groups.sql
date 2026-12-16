-- +goose Up
DELETE FROM chat_conversations
WHERE id IN (SELECT conversation_id FROM chat_auto_groups WHERE scope = 'city');

ALTER TABLE chat_auto_groups
    DROP CONSTRAINT chat_auto_groups_scope_check,
    ADD CONSTRAINT chat_auto_groups_scope_check CHECK (scope IN ('everyone', 'university', 'programme'));

-- +goose Down
ALTER TABLE chat_auto_groups
    DROP CONSTRAINT chat_auto_groups_scope_check,
    ADD CONSTRAINT chat_auto_groups_scope_check CHECK (scope IN ('everyone', 'city', 'university', 'programme'));
