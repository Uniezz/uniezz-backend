-- +goose Up
CREATE VIEW email_news_subscribers AS
SELECT user_id
FROM push_settings
WHERE email_news_at IS NOT NULL;

-- +goose Down
DROP VIEW email_news_subscribers;
