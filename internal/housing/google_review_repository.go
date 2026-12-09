package housing

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type googleReviewRow struct {
	ID          uuid.UUID
	DormID      uuid.UUID
	Rating      int
	Content     string
	PublishedAt time.Time
}

type googleReviewFields struct {
	GoogleReviewID string
	Rating         int
	Content        string
	PublishedAt    *time.Time
}

type googleReviewFilter struct {
	DormID uuid.UUID
	After  *pageCursor
	Limit  int
}

type googleReviewRepository struct {
	db database.DB
}

func newGoogleReviewRepository(db database.DB) *googleReviewRepository {
	return &googleReviewRepository{db: db}
}

const googleReviewColumns = `g.id, g.dorm_id, g.rating, g.content, g.published_at`

func scanGoogleReview(row pgx.Row) (*googleReviewRow, error) {
	var g googleReviewRow
	if err := row.Scan(&g.ID, &g.DormID, &g.Rating, &g.Content, &g.PublishedAt); err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *googleReviewRepository) list(ctx context.Context, f googleReviewFilter) ([]googleReviewRow, error) {
	var args database.Args
	arg := args.Add

	query := `SELECT ` + googleReviewColumns + ` FROM dorm_google_reviews g WHERE g.dorm_id = ` + arg(f.DormID) + ` AND NOT g.hidden`
	if f.After != nil {
		query += " AND (g.published_at, g.id) < (" + arg(f.After.CreatedAt) + ", " + arg(f.After.ID) + ")"
	}
	query += " ORDER BY g.published_at DESC, g.id DESC LIMIT " + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list google reviews: %w", err)
	}
	defer rows.Close()

	var reviews []googleReviewRow
	for rows.Next() {
		review, err := scanGoogleReview(rows)
		if err != nil {
			return nil, fmt.Errorf("scan google review: %w", err)
		}
		reviews = append(reviews, *review)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list google reviews: %w", err)
	}
	return reviews, nil
}

func (r *googleReviewRepository) saveMany(ctx context.Context, dormID uuid.UUID, reviews []googleReviewFields) error {
	if len(reviews) == 0 {
		return nil
	}
	ids := make([]string, len(reviews))
	ratings := make([]int, len(reviews))
	contents := make([]string, len(reviews))
	published := make([]*time.Time, len(reviews))
	for i, g := range reviews {
		ids[i], ratings[i], contents[i], published[i] = g.GoogleReviewID, g.Rating, g.Content, g.PublishedAt
	}

	const query = `
		INSERT INTO dorm_google_reviews (dorm_id, google_review_id, rating, content, published_at)
		SELECT $1, r.id, r.rating, r.content, COALESCE(r.published_at, NOW())
		FROM unnest($2::text[], $3::int[], $4::text[], $5::timestamptz[]) AS r(id, rating, content, published_at)
		ON CONFLICT (dorm_id, google_review_id) DO UPDATE SET rating = EXCLUDED.rating, content = EXCLUDED.content
		WHERE (dorm_google_reviews.rating, dorm_google_reviews.content) IS DISTINCT FROM (EXCLUDED.rating, EXCLUDED.content)`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, dormID, ids, ratings, contents, published); err != nil {
		return fmt.Errorf("save google reviews: %w", err)
	}
	return nil
}

func (r *googleReviewRepository) deleteByDorm(ctx context.Context, dormID uuid.UUID) error {
	const query = `DELETE FROM dorm_google_reviews WHERE dorm_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, dormID); err != nil {
		return fmt.Errorf("delete google reviews: %w", err)
	}
	return nil
}

func (r *googleReviewRepository) hide(ctx context.Context, id uuid.UUID) error {
	const query = `UPDATE dorm_google_reviews SET hidden = TRUE WHERE id = $1 AND NOT hidden`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("hide google review: %w", err)
	}
	return nil
}
