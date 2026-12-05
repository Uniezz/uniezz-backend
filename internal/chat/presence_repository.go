package chat

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type lastSeenRow struct {
	UserID  uuid.UUID
	Visible bool
	SeenAt  *time.Time
}

type presenceRepository struct {
	db database.DB
}

func newPresenceRepository(db database.DB) *presenceRepository {
	return &presenceRepository{db: db}
}

func (r *presenceRepository) touch(ctx context.Context, userIDs []uuid.UUID) (time.Time, error) {
	const query = `
		INSERT INTO chat_last_seen (user_id)
		SELECT p.id FROM unnest($1::uuid[]) AS t(id)
		JOIN public_profiles p ON p.id = t.id
		ON CONFLICT (user_id) DO UPDATE SET seen_at = NOW()
		RETURNING seen_at`
	var seenAt time.Time
	rows, err := r.db.Conn(ctx).Query(ctx, query, userIDs)
	if err != nil {
		return seenAt, fmt.Errorf("touch last seen: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&seenAt); err != nil {
			return seenAt, fmt.Errorf("scan last seen: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return seenAt, fmt.Errorf("touch last seen: %w", err)
	}
	return seenAt, nil
}

func (r *presenceRepository) listWatchers(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	args := database.Args{userID}
	query := `
		SELECT ` + peerOf("$1") + `
		FROM chat_conversations c
		WHERE (c.direct_user_low = $1 OR c.direct_user_high = $1)
		  AND COALESCE((SELECT s.last_seen_visible FROM chat_settings s WHERE s.user_id = $1), TRUE)
		  AND (c.status = ` + args.Add(StatusApproved) + ` OR ` + pairConnected("$1") + `)
		  AND ` + pairOpen("$1")
	return scanUUIDs(ctx, r.db, "list presence watchers", query, args...)
}

func (r *presenceRepository) listLastSeen(ctx context.Context, userIDs []uuid.UUID) ([]lastSeenRow, error) {
	const query = `
		SELECT u.id, COALESCE(s.last_seen_visible, TRUE), l.seen_at
		FROM unnest($1::uuid[]) AS u(id)
		LEFT JOIN chat_settings s ON s.user_id = u.id
		LEFT JOIN chat_last_seen l ON l.user_id = u.id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("list last seen: %w", err)
	}
	defer rows.Close()

	var out []lastSeenRow
	for rows.Next() {
		var row lastSeenRow
		if err := rows.Scan(&row.UserID, &row.Visible, &row.SeenAt); err != nil {
			return nil, fmt.Errorf("scan last seen: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list last seen: %w", err)
	}
	return out, nil
}
