package connections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const foreignKeyViolation = "23503"

type blockRepository struct {
	db database.DB
}

type blockedUserRow struct {
	ID        uuid.UUID
	BlockedAt time.Time
}

type blockCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

func newBlockRepository(db database.DB) *blockRepository {
	return &blockRepository{db: db}
}

func (r *blockRepository) insert(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	// Staff cannot be blocked. The lock orders the block against a role granted at the same time, as a ban does;
	// it takes both students in id order, as a follow does, so the two never deadlock.
	const query = `
		WITH locked AS (
			SELECT id FROM users WHERE id IN ($1, $2) ORDER BY id FOR UPDATE
		),
		target AS (
			SELECT l.id, EXISTS (SELECT 1 FROM staff_role_names s WHERE s.user_id = l.id) AS staff
			FROM locked l
			WHERE l.id = $2
		),
		blocked AS (
			INSERT INTO blocks (blocker_id, blocked_id) SELECT $1, id FROM target WHERE NOT staff
			ON CONFLICT DO NOTHING
		)
		SELECT staff FROM target`
	var staff bool
	err := r.db.Conn(ctx).QueryRow(ctx, query, blockerID, blockedID).Scan(&staff)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err == nil && staff {
		return ErrTargetIsStaff
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("block student: %w", err)
	}
	return nil
}

func (r *blockRepository) delete(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	const query = `DELETE FROM blocks WHERE blocker_id = $1 AND blocked_id = $2`
	_, err := r.db.Conn(ctx).Exec(ctx, query, blockerID, blockedID)
	if err != nil {
		return fmt.Errorf("unblock student: %w", err)
	}
	return nil
}

func (r *blockRepository) list(ctx context.Context, blockerID uuid.UUID, after *blockCursor, limit int) ([]blockedUserRow, error) {
	args := database.Args{blockerID}
	arg := args.Add

	where := ""
	if after != nil {
		where = " AND (created_at, blocked_id) < (" + arg(after.CreatedAt) + ", " + arg(after.ID) + ")"
	}
	query := `
		SELECT blocked_id, created_at
		FROM blocks
		WHERE blocker_id = $1` + where + `
		ORDER BY created_at DESC, blocked_id DESC
		LIMIT ` + arg(limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list blocked users: %w", err)
	}
	defer rows.Close()

	var users []blockedUserRow
	for rows.Next() {
		var user blockedUserRow
		if err := rows.Scan(&user.ID, &user.BlockedAt); err != nil {
			return nil, fmt.Errorf("scan blocked user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list blocked users: %w", err)
	}
	return users, nil
}
