-- +goose Up
CREATE OR REPLACE VIEW student_styles AS
SELECT user_id, name_hue, badge, frame, message_hue
FROM worn_styles;

-- +goose Down
DROP VIEW student_styles;
CREATE VIEW student_styles AS
SELECT user_id, name_hue, badge, frame
FROM worn_styles;
