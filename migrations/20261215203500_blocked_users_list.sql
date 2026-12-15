-- +goose Up
CREATE INDEX IF NOT EXISTS idx_blocks_blocker_created_at
    ON blocks (blocker_id, created_at DESC, blocked_id DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_blocks_blocker_created_at;
