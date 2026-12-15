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

ALTER TABLE users ALTER COLUMN name_search SET EXPRESSION AS
    (public.search_text(COALESCE(first_name, '') || ' ' || COALESCE(last_name, '') || ' ' || COALESCE(username, '')));

-- +goose Down
ALTER TABLE users ALTER COLUMN name_search SET EXPRESSION AS
    (public.search_text(COALESCE(first_name, '') || ' ' || COALESCE(last_name, '')));

DROP INDEX uq_users_username_lower;

ALTER TABLE users
    DROP CONSTRAINT users_username_check,
    DROP COLUMN profile_names_customized,
    DROP COLUMN username_changed_at,
    DROP COLUMN username;
