-- +goose Up
ALTER TABLE users
    ADD COLUMN username VARCHAR(30),
    ADD COLUMN username_changed_at TIMESTAMPTZ,
    ADD COLUMN profile_names_customized BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT users_username_check CHECK (
        username IS NULL OR (
            username ~ '^[a-z0-9_.]{3,30}$'
            AND username NOT IN ('admin', 'uniezz', 'moderator')
        )
    );

CREATE UNIQUE INDEX uq_users_username_lower
    ON users (LOWER(username))
    WHERE username IS NOT NULL;

DROP VIEW profile_cards;
CREATE VIEW profile_cards AS
SELECT u.id, u.first_name, u.last_name, u.username, u.university_id, u.avatar_media_id, p.programme_name
FROM users u
LEFT JOIN student_programmes p ON p.user_id = u.id AND p.is_primary
WHERE u.deleted_at IS NULL
  AND u.banned_at IS NULL
  AND u.onboarded_at IS NOT NULL;

DROP VIEW public_profiles;
ALTER TABLE users DROP COLUMN name_search;
ALTER TABLE users ADD COLUMN name_search TEXT NOT NULL GENERATED ALWAYS AS
    (public.search_text(COALESCE(first_name, '') || ' ' || COALESCE(last_name, '') || ' ' || COALESCE(username, ''))) STORED;
CREATE INDEX idx_users_name_search ON users USING gin (name_search public.gin_trgm_ops);

CREATE VIEW public_profiles AS
SELECT id, first_name, last_name, username, university_id, avatar_media_id, name_search, created_at
FROM users
WHERE deleted_at IS NULL;

ALTER TABLE moderation_actions
    DROP CONSTRAINT moderation_actions_type_check,
    ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban', 'reset_username'
    ));

-- +goose Down
DELETE FROM moderation_actions WHERE type = 'reset_username';
ALTER TABLE moderation_actions
    DROP CONSTRAINT moderation_actions_type_check,
    ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban'
    ));

DROP VIEW profile_cards;
DROP VIEW public_profiles;
ALTER TABLE users DROP COLUMN name_search;
ALTER TABLE users DROP COLUMN profile_names_customized;
ALTER TABLE users DROP COLUMN username_changed_at;
ALTER TABLE users DROP COLUMN username;
ALTER TABLE users ADD COLUMN name_search TEXT NOT NULL GENERATED ALWAYS AS
    (public.search_text(COALESCE(first_name, '') || ' ' || COALESCE(last_name, ''))) STORED;
CREATE INDEX idx_users_name_search ON users USING gin (name_search public.gin_trgm_ops);

CREATE VIEW public_profiles AS
SELECT id, first_name, last_name, university_id, avatar_media_id, name_search, created_at
FROM users
WHERE deleted_at IS NULL;

CREATE VIEW profile_cards AS
SELECT u.id, u.first_name, u.last_name, u.university_id, u.avatar_media_id, p.programme_name
FROM users u
LEFT JOIN student_programmes p ON p.user_id = u.id AND p.is_primary
WHERE u.deleted_at IS NULL
  AND u.banned_at IS NULL
  AND u.onboarded_at IS NOT NULL
  AND u.first_name IS NOT NULL
  AND u.last_name IS NOT NULL;
