-- +goose Up
CREATE TABLE dorm_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    dorm_id UUID NOT NULL REFERENCES dorms(id) ON DELETE CASCADE,
    author_id UUID NOT NULL REFERENCES users(id),
    rating SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    content TEXT NOT NULL CHECK (char_length(content) BETWEEN 1 AND 1000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER set_dorm_reviews_updated_at
BEFORE UPDATE ON dorm_reviews
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE UNIQUE INDEX uq_dorm_reviews_author ON dorm_reviews (dorm_id, author_id);
CREATE INDEX idx_dorm_reviews_dorm_id_created_at ON dorm_reviews (dorm_id, created_at DESC, id DESC);
CREATE INDEX idx_dorm_reviews_author_id ON dorm_reviews (author_id);

-- +goose Down
DROP TABLE dorm_reviews;
