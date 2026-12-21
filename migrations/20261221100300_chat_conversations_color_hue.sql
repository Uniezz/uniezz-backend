-- +goose Up
ALTER TABLE chat_conversations ADD COLUMN color_hue INT CHECK (color_hue BETWEEN 0 AND 359);

-- +goose Down
ALTER TABLE chat_conversations DROP COLUMN color_hue;
