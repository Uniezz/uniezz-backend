-- +goose Up
-- false: the student reads other students' text as written, never translated
ALTER TABLE users ADD COLUMN translate_content BOOLEAN NOT NULL DEFAULT TRUE;

CREATE OR REPLACE VIEW user_languages AS
SELECT id, language, translate_content
FROM users
WHERE deleted_at IS NULL;

-- +goose Down
DROP VIEW user_languages;

CREATE VIEW user_languages AS
SELECT id, language
FROM users
WHERE deleted_at IS NULL;

ALTER TABLE users DROP COLUMN translate_content;
