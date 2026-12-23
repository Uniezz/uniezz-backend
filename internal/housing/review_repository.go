package housing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	foreignKeyViolation      = "23503"
	dormReviewDormForeignKey = "dorm_reviews_dorm_id_fkey"
)

type reviewRow struct {
	ID        uuid.UUID
	DormID    uuid.UUID
	AuthorID  uuid.UUID
	Rating    int
	Content   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type reviewFilter struct {
	ViewerID *uuid.UUID
	Language translate.Language
	DormID   uuid.UUID
	After    *pageCursor
	Limit    int
}

type pageCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

func decodePageCursor(cursor string) (*pageCursor, error) {
	if cursor == "" {
		return nil, nil
	}
	var after pageCursor
	if err := httpapi.DecodeCursor(cursor, &after); err != nil {
		return nil, err
	}
	return &after, nil
}

type reviewRepository struct {
	db database.DB
}

func newReviewRepository(db database.DB) *reviewRepository {
	return &reviewRepository{db: db}
}

const reviewColumns = `r.id, r.dorm_id, r.author_id, r.rating, r.content, r.created_at, r.updated_at`

const translatedReviewColumns = `r.id, r.dorm_id, r.author_id, r.rating, COALESCE(tr.content, r.content), r.created_at, r.updated_at`

func scanReview(row pgx.Row) (*reviewRow, error) {
	var r reviewRow
	if err := row.Scan(&r.ID, &r.DormID, &r.AuthorID, &r.Rating, &r.Content, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *reviewRepository) getRating(ctx context.Context, dormID, authorID uuid.UUID) (int, bool, error) {
	const query = `SELECT rating FROM dorm_reviews WHERE dorm_id = $1 AND author_id = $2`
	var rating int
	err := r.db.Conn(ctx).QueryRow(ctx, query, dormID, authorID).Scan(&rating)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("get dorm review rating: %w", err)
	}
	return rating, true, nil
}

func (r *reviewRepository) save(ctx context.Context, dormID, authorID uuid.UUID, rating int, content string) (*reviewRow, error) {
	const query = `
		INSERT INTO dorm_reviews AS r (dorm_id, author_id, rating, content)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (dorm_id, author_id) DO UPDATE SET rating = EXCLUDED.rating, content = EXCLUDED.content
		RETURNING ` + reviewColumns
	row, err := scanReview(r.db.Conn(ctx).QueryRow(ctx, query, dormID, authorID, rating, content))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == dormReviewDormForeignKey {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("save dorm review: %w", err)
	}
	return row, nil
}

func (r *reviewRepository) get(ctx context.Context, id uuid.UUID) (*reviewRow, error) {
	const query = `SELECT ` + reviewColumns + ` FROM dorm_reviews r WHERE r.id = $1`
	row, err := scanReview(r.db.Conn(ctx).QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get dorm review: %w", err)
	}
	return row, nil
}

func (r *reviewRepository) list(ctx context.Context, f reviewFilter) ([]reviewRow, error) {
	var args database.Args
	arg := args.Add

	viewer := arg(f.ViewerID)
	query := `SELECT ` + translatedReviewColumns + ` FROM dorm_reviews r
		LEFT JOIN dorm_review_translations tr ON tr.review_id = r.id AND tr.language = ` + arg(f.Language) + ` AND r.author_id IS DISTINCT FROM ` + viewer + `
		WHERE r.dorm_id = ` + arg(f.DormID) + ` AND ` + auth.NotHidden(viewer, "r.author_id")
	if f.After != nil {
		query += " AND (r.created_at, r.id) < (" + arg(f.After.CreatedAt) + ", " + arg(f.After.ID) + ")"
	}
	query += " ORDER BY r.created_at DESC, r.id DESC LIMIT " + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list dorm reviews: %w", err)
	}
	defer rows.Close()

	var reviews []reviewRow
	for rows.Next() {
		review, err := scanReview(rows)
		if err != nil {
			return nil, fmt.Errorf("scan dorm review: %w", err)
		}
		reviews = append(reviews, *review)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list dorm reviews: %w", err)
	}
	return reviews, nil
}

func (r *reviewRepository) delete(ctx context.Context, dormID, authorID uuid.UUID) (int, bool, error) {
	const query = `DELETE FROM dorm_reviews WHERE dorm_id = $1 AND author_id = $2 RETURNING rating`
	var rating int
	err := r.db.Conn(ctx).QueryRow(ctx, query, dormID, authorID).Scan(&rating)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("delete dorm review: %w", err)
	}
	return rating, true, nil
}

func (r *reviewRepository) dormsReviewedBy(ctx context.Context, authorID uuid.UUID) ([]uuid.UUID, error) {
	const query = `SELECT dorm_id FROM dorm_reviews WHERE author_id = $1 ORDER BY dorm_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, authorID)
	if err != nil {
		return nil, fmt.Errorf("list reviewed dorms: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list reviewed dorms: %w", err)
	}
	return ids, nil
}

func (r *reviewRepository) deleteByID(ctx context.Context, id uuid.UUID) (int, bool, error) {
	const query = `DELETE FROM dorm_reviews WHERE id = $1 RETURNING rating`
	var rating int
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&rating)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("delete dorm review: %w", err)
	}
	return rating, true, nil
}

type newReviewsRow struct {
	DormID  uuid.UUID
	Name    string
	UserIDs []uuid.UUID
}

// newSince lists the dorms reviewed in the last `since` with the students to tell; each student gets one
// dorm, the latest reviewed.
func (r *reviewRepository) newSince(ctx context.Context, since time.Duration) ([]newReviewsRow, error) {
	query := `
		SELECT p.id, p.name, array_agg(x.user_id)
		FROM (
			SELECT DISTINCT ON (w.user_id) w.user_id, n.dorm_id
			FROM dorm_reviews n
			JOIN (SELECT dorm_id, author_id AS user_id FROM dorm_reviews) w ON w.dorm_id = n.dorm_id AND w.user_id <> n.author_id
			WHERE n.created_at > NOW() - $1::interval AND ` + auth.NotHidden("w.user_id", "n.author_id") + `
			ORDER BY w.user_id, n.created_at DESC, n.id
		) x
		JOIN dorms p ON p.id = x.dorm_id
		GROUP BY p.id, p.name`
	rows, err := r.db.Conn(ctx).Query(ctx, query, since)
	if err != nil {
		return nil, fmt.Errorf("list new dorm reviews: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[newReviewsRow])
	if err != nil {
		return nil, fmt.Errorf("list new dorm reviews: %w", err)
	}
	return items, nil
}
