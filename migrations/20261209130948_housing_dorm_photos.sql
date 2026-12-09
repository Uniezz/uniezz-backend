-- +goose Up
CREATE TABLE dorm_photos (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    dorm_id UUID NOT NULL REFERENCES dorms(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES media(id),
    uploaded_by UUID NOT NULL REFERENCES users(id),
    source TEXT NOT NULL CHECK (source IN ('staff', 'student', 'google')),
    status TEXT NOT NULL CHECK (status IN ('pending', 'approved')),
    source_url TEXT CHECK (char_length(source_url) BETWEEN 1 AND 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER set_dorm_photos_updated_at
BEFORE UPDATE ON dorm_photos
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE UNIQUE INDEX uq_dorm_photos_media_id ON dorm_photos (media_id);
CREATE UNIQUE INDEX uq_dorm_photos_source_url ON dorm_photos (dorm_id, source_url);
CREATE INDEX idx_dorm_photos_dorm_id_status_created_at ON dorm_photos (dorm_id, status, created_at DESC, id DESC);
CREATE INDEX idx_dorm_photos_status_created_at ON dorm_photos (status, created_at DESC, id DESC);
CREATE INDEX idx_dorm_photos_uploaded_by ON dorm_photos (uploaded_by);

-- +goose Down
DROP TABLE dorm_photos;
