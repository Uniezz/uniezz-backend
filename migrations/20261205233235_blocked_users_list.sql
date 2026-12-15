-- +goose Up
CREATE INDEX idx_blocks_blocker_created_at
    ON blocks (blocker_id, created_at DESC, blocked_id DESC);

-- +goose Down
DROP INDEX idx_blocks_blocker_created_at;
