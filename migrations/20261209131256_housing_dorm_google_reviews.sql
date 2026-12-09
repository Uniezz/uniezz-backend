-- +goose Up
CREATE TABLE dorm_google_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    dorm_id UUID NOT NULL REFERENCES dorms(id) ON DELETE CASCADE,
    google_review_id TEXT NOT NULL CHECK (char_length(google_review_id) BETWEEN 1 AND 500),
    rating SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    content TEXT NOT NULL CHECK (char_length(content) BETWEEN 1 AND 4000),
    published_at TIMESTAMPTZ NOT NULL,
    hidden BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER set_dorm_google_reviews_updated_at
BEFORE UPDATE ON dorm_google_reviews
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE UNIQUE INDEX uq_dorm_google_reviews_review ON dorm_google_reviews (dorm_id, google_review_id);
CREATE INDEX idx_dorm_google_reviews_dorm_id_published_at ON dorm_google_reviews (dorm_id, published_at DESC, id DESC);

-- +goose Down
DROP TABLE dorm_google_reviews;
