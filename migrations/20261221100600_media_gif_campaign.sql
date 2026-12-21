-- +goose Up
SET LOCAL lock_timeout = '3s';

ALTER TABLE media DROP CONSTRAINT media_content_type_check;
ALTER TABLE media ADD CONSTRAINT media_content_type_check
    CHECK (content_type IN (
        'image/jpeg', 'image/png', 'image/webp', 'image/gif',
        'application/pdf',
        'application/msword',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        'application/vnd.ms-excel',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        'application/vnd.ms-powerpoint',
        'application/vnd.openxmlformats-officedocument.presentationml.presentation',
        'text/plain',
        'text/markdown',
        'application/zip'
    )) NOT VALID;
ALTER TABLE media VALIDATE CONSTRAINT media_content_type_check;

ALTER TABLE media DROP CONSTRAINT media_kind_check;
ALTER TABLE media ADD CONSTRAINT media_kind_check
    CHECK (kind IN ('avatar', 'banner', 'feed', 'chat', 'exam', 'link_preview', 'dorm', 'group_avatar', 'student_id', 'campaign')) NOT VALID;
ALTER TABLE media VALIDATE CONSTRAINT media_kind_check;

-- +goose Down
SET LOCAL lock_timeout = '3s';

DELETE FROM media WHERE kind = 'campaign';
ALTER TABLE media DROP CONSTRAINT media_kind_check;
ALTER TABLE media ADD CONSTRAINT media_kind_check
    CHECK (kind IN ('avatar', 'banner', 'feed', 'chat', 'exam', 'link_preview', 'dorm', 'group_avatar', 'student_id')) NOT VALID;
ALTER TABLE media VALIDATE CONSTRAINT media_kind_check;

UPDATE users SET avatar_media_id = NULL WHERE avatar_media_id IN (SELECT id FROM media WHERE content_type = 'image/gif');
DELETE FROM media WHERE content_type = 'image/gif';
ALTER TABLE media DROP CONSTRAINT media_content_type_check;
ALTER TABLE media ADD CONSTRAINT media_content_type_check
    CHECK (content_type IN (
        'image/jpeg', 'image/png', 'image/webp',
        'application/pdf',
        'application/msword',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        'application/vnd.ms-excel',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        'application/vnd.ms-powerpoint',
        'application/vnd.openxmlformats-officedocument.presentationml.presentation',
        'text/plain',
        'text/markdown',
        'application/zip'
    )) NOT VALID;
ALTER TABLE media VALIDATE CONSTRAINT media_content_type_check;
