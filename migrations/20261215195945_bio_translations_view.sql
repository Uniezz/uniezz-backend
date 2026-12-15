-- +goose Up
CREATE VIEW bio_translations AS
SELECT user_id, language, bio
FROM profile_bio_translations;

-- +goose Down
DROP VIEW bio_translations;
