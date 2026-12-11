-- +goose Up
ALTER TABLE users
    ADD COLUMN verified_at TIMESTAMPTZ,
    ADD COLUMN verified_by TEXT CHECK (verified_by IN ('usos', 'email', 'document')),
    ADD CONSTRAINT check_verified_by_set CHECK ((verified_at IS NULL) = (verified_by IS NULL));

-- every account before this migration logged in through its university, so it is a verified student
UPDATE users
SET verified_at = created_at,
    verified_by = CASE WHEN usos_user_id IS NOT NULL THEN 'usos' ELSE 'email' END;

-- +goose Down
ALTER TABLE users
    DROP CONSTRAINT check_verified_by_set,
    DROP COLUMN verified_by,
    DROP COLUMN verified_at;
