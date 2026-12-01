-- +goose Up
-- A removed rating keeps its row with a NULL rating, so rating the same item again earns no second reward.
ALTER TABLE course_ratings ALTER COLUMN rating DROP NOT NULL;
ALTER TABLE professor_ratings ALTER COLUMN rating DROP NOT NULL;

-- +goose Down
DELETE FROM professor_ratings WHERE rating IS NULL;
ALTER TABLE professor_ratings ALTER COLUMN rating SET NOT NULL;
DELETE FROM course_ratings WHERE rating IS NULL;
ALTER TABLE course_ratings ALTER COLUMN rating SET NOT NULL;
