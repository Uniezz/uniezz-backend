-- +goose Up
CREATE OR REPLACE VIEW supported_universities AS
SELECT id, name, radon_institution_id, city
FROM universities;

-- +goose Down
DROP VIEW supported_universities;

CREATE VIEW supported_universities AS
SELECT id, name, radon_institution_id
FROM universities;
