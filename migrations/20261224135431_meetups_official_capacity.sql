-- +goose Up
ALTER TABLE meetups DROP CONSTRAINT meetups_capacity_check;
ALTER TABLE meetups ADD CONSTRAINT meetups_capacity_check
    CHECK (capacity >= 2 AND capacity <= CASE WHEN official THEN 500 ELSE 20 END);

-- +goose Down
DELETE FROM meetups WHERE capacity > 20;
ALTER TABLE meetups DROP CONSTRAINT meetups_capacity_check;
ALTER TABLE meetups ADD CONSTRAINT meetups_capacity_check CHECK (capacity BETWEEN 2 AND 20);
