-- +goose Up
CREATE TABLE dorms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 3 AND 150),
    address TEXT CHECK (char_length(address) BETWEEN 1 AND 300),
    latitude DOUBLE PRECISION CHECK (latitude BETWEEN -90 AND 90),
    longitude DOUBLE PRECISION CHECK (longitude BETWEEN -180 AND 180),
    description TEXT CHECK (char_length(description) BETWEEN 1 AND 5000),
    price_min_pln INT,
    price_max_pln INT,
    prices_checked_on DATE,
    google_maps_url TEXT CHECK (char_length(google_maps_url) BETWEEN 1 AND 500),
    google_place_id TEXT,
    google_rating NUMERIC(2, 1) CHECK (google_rating BETWEEN 1 AND 5),
    google_review_count INT CHECK (google_review_count >= 0),
    google_imported_at TIMESTAMPTZ,
    rating_count INT NOT NULL DEFAULT 0 CHECK (rating_count >= 0),
    rating_sum INT NOT NULL DEFAULT 0 CHECK (rating_sum >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT dorms_location_check CHECK ((latitude IS NULL) = (longitude IS NULL)),
    CONSTRAINT dorms_prices_check CHECK (
        (price_min_pln IS NULL AND price_max_pln IS NULL AND prices_checked_on IS NULL)
        OR (price_min_pln IS NOT NULL AND price_max_pln IS NOT NULL AND prices_checked_on IS NOT NULL
            AND price_min_pln BETWEEN 0 AND 100000 AND price_max_pln BETWEEN price_min_pln AND 100000)
    )
);

CREATE TRIGGER set_dorms_updated_at
BEFORE UPDATE ON dorms
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE INDEX idx_dorms_name_id ON dorms (name, id);

CREATE TABLE dorm_universities (
    dorm_id UUID NOT NULL REFERENCES dorms(id) ON DELETE CASCADE,
    university_id VARCHAR(32) NOT NULL,
    PRIMARY KEY (dorm_id, university_id)
);

CREATE INDEX idx_dorm_universities_university_id ON dorm_universities (university_id, dorm_id);

-- +goose Down
DROP TABLE dorm_universities;
DROP TABLE dorms;
