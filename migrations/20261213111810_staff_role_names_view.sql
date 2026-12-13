-- +goose Up
CREATE VIEW staff_role_names AS
SELECT ur.user_id, r.name
FROM user_roles ur
JOIN roles r ON r.key = ur.role;

-- +goose Down
DROP VIEW staff_role_names;
