package meetups

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type requestRow struct {
	UserID    uuid.UUID
	CreatedAt time.Time
}

type requestCursor struct {
	CreatedAt time.Time `json:"c"`
	UserID    uuid.UUID `json:"i"`
}

type requestFilter struct {
	AuthorID uuid.UUID
	MeetupID uuid.UUID
	After    *requestCursor
	Limit    int
}

type requestRepository struct {
	db database.DB
}

func newRequestRepository(db database.DB) *requestRepository {
	return &requestRepository{db: db}
}

func (r *requestRepository) insert(ctx context.Context, meetupID, userID uuid.UUID) error {
	const query = `INSERT INTO meetup_requests (meetup_id, user_id) VALUES ($1, $2)`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, meetupID, userID); err != nil {
		return fmt.Errorf("insert request: %w", err)
	}
	return nil
}

func (r *requestRepository) list(ctx context.Context, f requestFilter) ([]requestRow, error) {
	var args database.Args
	arg := args.Add
	query := `SELECT q.user_id, q.created_at FROM meetup_requests q
		WHERE q.meetup_id = ` + arg(f.MeetupID) + ` AND q.refused_at IS NULL
		AND ` + auth.NotHidden(arg(f.AuthorID), "q.user_id")
	if f.After != nil {
		query += ` AND (q.created_at, q.user_id) > (` + arg(f.After.CreatedAt) + `, ` + arg(f.After.UserID) + `)`
	}
	query += ` ORDER BY q.created_at, q.user_id LIMIT ` + arg(f.Limit)
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	defer rows.Close()

	var items []requestRow
	for rows.Next() {
		var q requestRow
		if err := rows.Scan(&q.UserID, &q.CreatedAt); err != nil {
			return nil, fmt.Errorf("list requests: %w", err)
		}
		items = append(items, q)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	return items, nil
}

func (r *requestRepository) deletePending(ctx context.Context, meetupID, userID uuid.UUID) error {
	const query = `DELETE FROM meetup_requests WHERE meetup_id = $1 AND user_id = $2 AND refused_at IS NULL`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, meetupID, userID); err != nil {
		return fmt.Errorf("delete request: %w", err)
	}
	return nil
}

func (r *requestRepository) take(ctx context.Context, authorID, meetupID, userID uuid.UUID) error {
	query := `DELETE FROM meetup_requests q
		WHERE q.meetup_id = $2 AND q.user_id = $3 AND q.refused_at IS NULL AND ` + auth.NotHidden("$1", "q.user_id")
	result, err := r.db.Conn(ctx).Exec(ctx, query, authorID, meetupID, userID)
	if err != nil {
		return fmt.Errorf("take request: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *requestRepository) decline(ctx context.Context, meetupID, userID uuid.UUID) error {
	const query = `UPDATE meetup_requests SET refused_at = NOW() WHERE meetup_id = $1 AND user_id = $2 AND refused_at IS NULL`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, meetupID, userID); err != nil {
		return fmt.Errorf("decline request: %w", err)
	}
	return nil
}

func (r *requestRepository) refuse(ctx context.Context, meetupID, userID uuid.UUID) error {
	const query = `
		INSERT INTO meetup_requests (meetup_id, user_id, refused_at) VALUES ($1, $2, NOW())
		ON CONFLICT (meetup_id, user_id) DO UPDATE SET refused_at = NOW()`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, meetupID, userID); err != nil {
		return fmt.Errorf("refuse student: %w", err)
	}
	return nil
}
