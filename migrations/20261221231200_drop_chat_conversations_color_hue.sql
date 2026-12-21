-- +goose Up
-- The message colour moved to the student's style, the same in every conversation.
ALTER TABLE chat_conversations DROP COLUMN color_hue;

-- +goose Down
ALTER TABLE chat_conversations ADD COLUMN color_hue INT CHECK (color_hue BETWEEN 0 AND 359);
