-- +goose Up
CREATE VIEW sent_campaigns AS
SELECT id, texts, link, image_media_id
FROM campaigns
WHERE status = 'sent';

-- +goose Down
DROP VIEW sent_campaigns;
