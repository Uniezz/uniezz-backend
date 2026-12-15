-- +goose Up
-- translated_at IS NULL: not processed yet. translated_at set with language NULL: too short to translate.
ALTER TABLE feed_posts
    ADD COLUMN language TEXT CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN translated_at TIMESTAMPTZ;

ALTER TABLE feed_comments
    ADD COLUMN language TEXT CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN translated_at TIMESTAMPTZ;

CREATE INDEX idx_feed_posts_untranslated ON feed_posts ((COALESCE(edited_at, created_at)), id) WHERE translated_at IS NULL;
CREATE INDEX idx_feed_comments_untranslated ON feed_comments ((COALESCE(edited_at, created_at)), id) WHERE translated_at IS NULL AND content IS NOT NULL;

CREATE TABLE feed_post_translations (
    post_id UUID NOT NULL REFERENCES feed_posts(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (post_id, language)
);

CREATE TABLE feed_comment_translations (
    comment_id UUID NOT NULL REFERENCES feed_comments(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (comment_id, language)
);

-- +goose Down
DROP TABLE feed_comment_translations;
DROP TABLE feed_post_translations;

DROP INDEX idx_feed_comments_untranslated;
DROP INDEX idx_feed_posts_untranslated;

ALTER TABLE feed_comments
    DROP COLUMN translated_at,
    DROP COLUMN language;

ALTER TABLE feed_posts
    DROP COLUMN translated_at,
    DROP COLUMN language;
