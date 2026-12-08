-- +goose Up
SET LOCAL lock_timeout = '3s';

ALTER TABLE media ADD COLUMN file_name TEXT
    CONSTRAINT media_file_name_check CHECK (char_length(file_name) BETWEEN 1 AND 255);

-- +goose Down
SET LOCAL lock_timeout = '3s';

ALTER TABLE media DROP COLUMN file_name;
