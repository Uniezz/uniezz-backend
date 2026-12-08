-- +goose Up
CREATE OR REPLACE VIEW ready_media AS
SELECT id, kind, object_key, content_type, size_bytes, file_name
FROM media
WHERE status = 'ready';

-- +goose Down
DROP VIEW ready_media;
CREATE VIEW ready_media AS
SELECT id, kind, object_key
FROM media
WHERE status = 'ready';
