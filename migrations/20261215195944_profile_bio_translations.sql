-- +goose Up
-- bio_translated_at IS NULL: not processed yet. bio_translated_at set with bio_language NULL: nothing to translate.
ALTER TABLE users
    ADD COLUMN bio_language TEXT CHECK (bio_language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN bio_translated_at TIMESTAMPTZ;

CREATE INDEX idx_users_bio_untranslated ON users (created_at, id) WHERE bio_translated_at IS NULL AND bio IS NOT NULL AND bio <> '';

CREATE TABLE profile_bio_translations (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    bio TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, language)
);

-- +goose Down
DROP TABLE profile_bio_translations;

DROP INDEX idx_users_bio_untranslated;

ALTER TABLE users
    DROP COLUMN bio_translated_at,
    DROP COLUMN bio_language;
