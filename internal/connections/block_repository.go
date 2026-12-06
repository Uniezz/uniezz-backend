package connections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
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
	const query = `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	_, err := r.db.Conn(ctx).Exec(ctx, query, blockerID, blockedID)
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
	result, err := r.db.Conn(ctx).Exec(ctx, query, blockerID, blockedID)
	if err != nil {
		return fmt.Errorf("unblock student: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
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
