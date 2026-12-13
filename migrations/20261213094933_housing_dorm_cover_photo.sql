-- +goose Up
ALTER TABLE dorms ADD COLUMN cover_photo_id UUID REFERENCES dorm_photos(id) ON DELETE SET NULL;
CREATE INDEX idx_dorms_cover_photo_id ON dorms (cover_photo_id) WHERE cover_photo_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_dorms_cover_photo_id;
ALTER TABLE dorms DROP COLUMN IF EXISTS cover_photo_id;
