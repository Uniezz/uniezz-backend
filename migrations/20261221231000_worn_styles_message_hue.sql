-- +goose Up
-- The student's message bubbles in every conversation, seen by everyone, like the name colour.
ALTER TABLE worn_styles ADD COLUMN message_hue INT CHECK (message_hue BETWEEN 0 AND 359);

-- +goose Down
ALTER TABLE worn_styles DROP COLUMN message_hue;
