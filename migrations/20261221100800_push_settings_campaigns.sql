-- +goose Up
-- email_news_at is when the student agreed to news by email; null means they did not.
ALTER TABLE push_settings
    ADD COLUMN campaigns BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN email_news_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE push_settings
    DROP COLUMN email_news_at,
    DROP COLUMN campaigns;
