-- +goose Up
INSERT INTO university_domains (university_id, domain) VALUES ('wspa', 'wspa.edu.pl')
ON CONFLICT (domain) DO NOTHING;

-- +goose Down
DELETE FROM university_domains WHERE university_id = 'wspa' AND domain = 'wspa.edu.pl';
