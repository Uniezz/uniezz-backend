package study

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const professorReviewProfessorForeignKey = "professor_reviews_professor_id_fkey"

type professorReviewRow struct {
	ID          uuid.UUID
	ProfessorID uuid.UUID
	AuthorID    uuid.UUID
	Content     string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type professorReviewFilter struct {
	ViewerID    *uuid.UUID
	Language    translate.Language
	ProfessorID uuid.UUID
	After       *pageCursor
	Limit       int
}

type professorReviewRepository struct {
	db database.DB
}

func newProfessorReviewRepository(db database.DB) *professorReviewRepository {
	return &professorReviewRepository{db: db}
}

const professorReviewColumns = `r.id, r.professor_id, r.author_id, r.content, r.created_at, r.updated_at`

func scanProfessorReview(row pgx.Row, extra ...any) (*professorReviewRow, error) {
	var r professorReviewRow
	dest := []any{&r.ID, &r.ProfessorID, &r.AuthorID, &r.Content, &r.CreatedAt, &r.UpdatedAt}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *professorReviewRepository) save(ctx context.Context, professorID, authorID uuid.UUID, content string) (*professorReviewRow, bool, error) {
	const query = `
		INSERT INTO professor_reviews AS r (professor_id, author_id, content)
		VALUES ($1, $2, $3)
		ON CONFLICT (professor_id, author_id) DO UPDATE SET content = EXCLUDED.content
		RETURNING ` + professorReviewColumns + `, r.translated_at IS NULL`
	var untranslated bool
	row, err := scanProfessorReview(r.db.Conn(ctx).QueryRow(ctx, query, professorID, authorID, content), &untranslated)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == professorReviewProfessorForeignKey {
		return nil, false, ErrNotFound
	}
	if err != nil {
		return nil, false, fmt.Errorf("save professor review: %w", err)
	}
	return row, untranslated, nil
}

func (r *professorReviewRepository) get(ctx context.Context, id uuid.UUID) (*professorReviewRow, error) {
	const query = `SELECT ` + professorReviewColumns + ` FROM professor_reviews r WHERE r.id = $1`
	row, err := scanProfessorReview(r.db.Conn(ctx).QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get professor review: %w", err)
	}
	return row, nil
}

func (r *professorReviewRepository) list(ctx context.Context, f professorReviewFilter) ([]professorReviewRow, error) {
	var args database.Args
	arg := args.Add

	viewer := arg(f.ViewerID)
	query := `SELECT r.id, r.professor_id, r.author_id, COALESCE(tr.content, r.content), r.created_at, r.updated_at
		FROM professor_reviews r
		LEFT JOIN professor_review_translations tr ON tr.review_id = r.id AND tr.language = ` + arg(f.Language) + `
			AND r.author_id IS DISTINCT FROM ` + viewer + `
		WHERE r.professor_id = ` + arg(f.ProfessorID) + ` AND ` + auth.NotHidden(viewer, "r.author_id")
	if f.After != nil {
		query += " AND (r.created_at, r.id) < (" + arg(f.After.CreatedAt) + ", " + arg(f.After.ID) + ")"
	}
	query += " ORDER BY r.created_at DESC, r.id DESC LIMIT " + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list professor reviews: %w", err)
	}
	defer rows.Close()

	var reviews []professorReviewRow
	for rows.Next() {
		review, err := scanProfessorReview(rows)
		if err != nil {
			return nil, fmt.Errorf("scan professor review: %w", err)
		}
		reviews = append(reviews, *review)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list professor reviews: %w", err)
	}
	return reviews, nil
}

func (r *professorReviewRepository) delete(ctx context.Context, professorID, authorID uuid.UUID) error {
	const query = `DELETE FROM professor_reviews WHERE professor_id = $1 AND author_id = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, professorID, authorID); err != nil {
		return fmt.Errorf("delete professor review: %w", err)
	}
	return nil
}

func (r *professorReviewRepository) deleteByAuthor(ctx context.Context, authorID uuid.UUID) error {
	const query = `DELETE FROM professor_reviews WHERE author_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, authorID); err != nil {
		return fmt.Errorf("delete professor reviews by author: %w", err)
	}
	return nil
}

func (r *professorReviewRepository) remove(ctx context.Context, id uuid.UUID) error {
	const query = `DELETE FROM professor_reviews WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("remove professor review: %w", err)
	}
	return nil
}

type newReviewsRow struct {
	ProfessorID uuid.UUID
	Name        string
	UserIDs     []uuid.UUID
}

// newSince lists the professors reviewed in the last `since` with the students to tell; each student gets one
// professor, the latest reviewed.
func (r *professorReviewRepository) newSince(ctx context.Context, since time.Duration) ([]newReviewsRow, error) {
	query := `
		SELECT p.id, p.name, array_agg(x.user_id)
		FROM (
			SELECT DISTINCT ON (w.user_id) w.user_id, n.professor_id
			FROM professor_reviews n
			JOIN (
				SELECT professor_id, user_id FROM professor_ratings WHERE rating IS NOT NULL
				UNION
				SELECT professor_id, author_id FROM professor_reviews
			) w ON w.professor_id = n.professor_id AND w.user_id <> n.author_id
			WHERE n.created_at > NOW() - $1::interval AND ` + auth.NotHidden("w.user_id", "n.author_id") + `
			ORDER BY w.user_id, n.created_at DESC, n.id
		) x
		JOIN professors p ON p.id = x.professor_id AND p.active
		GROUP BY p.id, p.name`
	rows, err := r.db.Conn(ctx).Query(ctx, query, since)
	if err != nil {
		return nil, fmt.Errorf("list new professor reviews: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[newReviewsRow])
	if err != nil {
		return nil, fmt.Errorf("list new professor reviews: %w", err)
	}
	return items, nil
}
