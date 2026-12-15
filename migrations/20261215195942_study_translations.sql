-- +goose Up
-- translated_at IS NULL: not processed yet. translated_at set with language NULL: nothing to translate.
ALTER TABLE courses
    ADD COLUMN language TEXT CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN translated_at TIMESTAMPTZ;

ALTER TABLE course_files
    ADD COLUMN language TEXT CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN translated_at TIMESTAMPTZ;

ALTER TABLE course_comments
    ADD COLUMN language TEXT CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN translated_at TIMESTAMPTZ;

ALTER TABLE professor_reviews
    ADD COLUMN language TEXT CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z]{2,4})?$'),
    ADD COLUMN translated_at TIMESTAMPTZ;

CREATE INDEX idx_courses_untranslated ON courses (created_at, id) WHERE translated_at IS NULL;
CREATE INDEX idx_course_files_untranslated ON course_files (created_at, id) WHERE translated_at IS NULL;
CREATE INDEX idx_course_comments_untranslated ON course_comments (created_at, id) WHERE translated_at IS NULL;
CREATE INDEX idx_professor_reviews_untranslated ON professor_reviews (created_at, id) WHERE translated_at IS NULL;

CREATE TABLE course_translations (
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (course_id, language)
);

CREATE TABLE course_file_translations (
    file_id UUID NOT NULL REFERENCES course_files(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    title TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (file_id, language)
);

CREATE TABLE course_comment_translations (
    comment_id UUID NOT NULL REFERENCES course_comments(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (comment_id, language)
);

CREATE TABLE professor_review_translations (
    review_id UUID NOT NULL REFERENCES professor_reviews(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language IN ('pl', 'en', 'uk', 'ru')),
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (review_id, language)
);

-- +goose Down
DROP TABLE professor_review_translations;
DROP TABLE course_comment_translations;
DROP TABLE course_file_translations;
DROP TABLE course_translations;

DROP INDEX idx_professor_reviews_untranslated;
DROP INDEX idx_course_comments_untranslated;
DROP INDEX idx_course_files_untranslated;
DROP INDEX idx_courses_untranslated;

ALTER TABLE professor_reviews
    DROP COLUMN translated_at,
    DROP COLUMN language;

ALTER TABLE course_comments
    DROP COLUMN translated_at,
    DROP COLUMN language;

ALTER TABLE course_files
    DROP COLUMN translated_at,
    DROP COLUMN language;

ALTER TABLE courses
    DROP COLUMN translated_at,
    DROP COLUMN language;
