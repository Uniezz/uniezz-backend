-- +goose Up
ALTER TABLE connection_actions ADD COLUMN super BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE connection_actions DROP COLUMN super;
