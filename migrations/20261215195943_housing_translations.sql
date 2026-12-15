-- +goose Up
-- translated_at IS NULL: not processed yet. translated_at set with language NULL: nothing to translate.
ALTER TABLE dorm_reviews
    ADD COLUMN language TEXT CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN translated_at TIMESTAMPTZ;

CREATE INDEX idx_dorm_reviews_untranslated ON dorm_reviews (created_at, id) WHERE translated_at IS NULL;

CREATE TABLE dorm_review_translations (
    review_id UUID NOT NULL REFERENCES dorm_reviews(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (review_id, language)
);

-- +goose Down
DROP TABLE dorm_review_translations;

DROP INDEX idx_dorm_reviews_untranslated;

ALTER TABLE dorm_reviews
    DROP COLUMN translated_at,
    DROP COLUMN language;
