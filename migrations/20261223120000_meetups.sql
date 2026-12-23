-- +goose Up
CREATE TABLE meetups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_key UUID,
    goal TEXT NOT NULL CHECK (char_length(goal) BETWEEN 1 AND 100),
    place TEXT NOT NULL CHECK (char_length(place) BETWEEN 1 AND 100),
    latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    public_latitude DOUBLE PRECISION NOT NULL CHECK (public_latitude BETWEEN -90 AND 90),
    public_longitude DOUBLE PRECISION NOT NULL CHECK (public_longitude BETWEEN -180 AND 180),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    capacity INT NOT NULL CHECK (capacity BETWEEN 2 AND 20),
    official BOOLEAN NOT NULL DEFAULT FALSE,
    canceled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT meetups_time_check CHECK (ends_at > starts_at),
    CONSTRAINT uq_meetups_author_client_key UNIQUE (author_id, client_key)
);

-- The map reads pins inside the visible box; the GiST index on the public point answers `<@ box`.
CREATE INDEX idx_meetups_public_point ON meetups USING GIST (point(public_longitude, public_latitude))
WHERE canceled_at IS NULL;
CREATE INDEX idx_meetups_author_id_ends_at ON meetups (author_id, ends_at);

CREATE TRIGGER set_meetups_updated_at
BEFORE UPDATE ON meetups
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE meetup_participants (
    meetup_id UUID NOT NULL REFERENCES meetups(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (meetup_id, user_id)
);

CREATE INDEX idx_meetup_participants_user_id ON meetup_participants (user_id);

-- +goose Down
DROP TABLE meetup_participants;
DROP TABLE meetups;
