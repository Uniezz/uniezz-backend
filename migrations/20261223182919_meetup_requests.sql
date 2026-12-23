-- +goose Up
CREATE TABLE meetup_requests (
    meetup_id UUID NOT NULL REFERENCES meetups(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    refused_at TIMESTAMPTZ,
    PRIMARY KEY (meetup_id, user_id)
);

CREATE INDEX idx_meetup_requests_meetup_id_created_at ON meetup_requests (meetup_id, created_at, user_id)
WHERE refused_at IS NULL;
CREATE INDEX idx_meetup_requests_user_id ON meetup_requests (user_id);

ALTER TABLE meetups
    ADD COLUMN requests_reminded_at TIMESTAMPTZ,
    ADD COLUMN chat_archived_at TIMESTAMPTZ;

CREATE INDEX idx_meetups_starts_at ON meetups (starts_at)
WHERE requests_reminded_at IS NULL AND canceled_at IS NULL;
CREATE INDEX idx_meetups_closed_at ON meetups (LEAST(canceled_at, ends_at))
WHERE chat_archived_at IS NULL;

-- +goose Down
DROP INDEX idx_meetups_closed_at;
DROP INDEX idx_meetups_starts_at;

ALTER TABLE meetups
    DROP COLUMN chat_archived_at,
    DROP COLUMN requests_reminded_at;

DROP TABLE meetup_requests;
