-- +goose Up
CREATE VIEW student_styles AS
SELECT user_id, name_hue, badge, frame
FROM worn_styles;

-- +goose Down
DROP VIEW student_styles;
