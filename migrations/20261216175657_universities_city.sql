-- +goose Up
SET LOCAL lock_timeout = '3s';

ALTER TABLE universities
    ADD COLUMN city TEXT NOT NULL DEFAULT 'Lublin' CHECK (char_length(city) BETWEEN 1 AND 80);

-- +goose Down
SET LOCAL lock_timeout = '3s';

ALTER TABLE universities
    DROP COLUMN city;
