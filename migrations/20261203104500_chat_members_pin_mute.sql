-- +goose Up
ALTER TABLE chat_members
    ADD COLUMN pinned_at TIMESTAMPTZ,
    ADD COLUMN muted BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN muted_until TIMESTAMPTZ,
    ADD CONSTRAINT chat_members_muted_until_check CHECK (muted OR muted_until IS NULL);

-- +goose Down
ALTER TABLE chat_members
    DROP CONSTRAINT chat_members_muted_until_check,
    DROP COLUMN muted_until,
    DROP COLUMN muted,
    DROP COLUMN pinned_at;
