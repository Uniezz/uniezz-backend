-- +goose Up
ALTER TABLE feed_posts ADD COLUMN frame_hue INT CHECK (frame_hue BETWEEN 0 AND 359);

-- +goose Down
ALTER TABLE feed_posts DROP COLUMN frame_hue;
