-- +goose Up
ALTER TABLE verification_requests ADD COLUMN back_media_id UUID REFERENCES media(id) ON DELETE SET NULL;
CREATE INDEX idx_verification_requests_back_media_id ON verification_requests (back_media_id);

-- +goose Down
DROP INDEX idx_verification_requests_back_media_id;
ALTER TABLE verification_requests DROP COLUMN back_media_id;
