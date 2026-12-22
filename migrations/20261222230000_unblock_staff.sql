-- +goose Up
-- Staff cannot be blocked any more: lift the blocks students already put on them.
DELETE FROM blocks WHERE blocked_id IN (SELECT user_id FROM user_roles);

-- +goose Down
-- The lifted blocks are not restored.
SELECT 1;
