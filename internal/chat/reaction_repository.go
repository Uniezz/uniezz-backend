package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type reactionRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Emoji     Emoji
	UpdatedAt time.Time
}

type reactionCountRow struct {
	MessageID uuid.UUID
	Emoji     Emoji
	Count     int
}

type reactionFilter struct {
	ViewerID  uuid.UUID
	MessageID uuid.UUID
	Emoji     Emoji
	After     *reactionCursor
	Limit     int
}

type reactionCursor struct {
	UpdatedAt time.Time `json:"u"`
	ID        uuid.UUID `json:"i"`
}

type reactionRepository struct {
	db database.DB
}

func newReactionRepository(db database.DB) *reactionRepository {
	return &reactionRepository{db: db}
}

func (r *reactionRepository) upsert(ctx context.Context, messageID, userID uuid.UUID, emoji Emoji) (bool, error) {
	const query = `
		INSERT INTO chat_message_reactions (message_id, user_id, emoji) VALUES ($1, $2, $3)
		ON CONFLICT (message_id, user_id) DO UPDATE SET emoji = EXCLUDED.emoji
		WHERE chat_message_reactions.emoji <> EXCLUDED.emoji`
	result, err := r.db.Conn(ctx).Exec(ctx, query, messageID, userID, emoji)
	if err != nil {
		return false, fmt.Errorf("save reaction: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

func (r *reactionRepository) delete(ctx context.Context, messageID, userID uuid.UUID) (bool, error) {
	const query = `DELETE FROM chat_message_reactions WHERE message_id = $1 AND user_id = $2`
	result, err := r.db.Conn(ctx).Exec(ctx, query, messageID, userID)
	if err != nil {
		return false, fmt.Errorf("delete reaction: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

func (r *reactionRepository) deleteOfMessage(ctx context.Context, messageID uuid.UUID) error {
	const query = `DELETE FROM chat_message_reactions WHERE message_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, messageID); err != nil {
		return fmt.Errorf("delete reactions: %w", err)
	}
	return nil
}

func (r *reactionRepository) counts(ctx context.Context, messageIDs []uuid.UUID) ([]reactionCountRow, error) {
	const query = `
		SELECT message_id, emoji, COUNT(*)
		FROM chat_message_reactions
		WHERE message_id = ANY($1)
		GROUP BY message_id, emoji
		ORDER BY message_id, COUNT(*) DESC, MIN(created_at), emoji`
	rows, err := r.db.Conn(ctx).Query(ctx, query, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("count reactions: %w", err)
	}
	defer rows.Close()

	var counts []reactionCountRow
	for rows.Next() {
		var c reactionCountRow
		if err := rows.Scan(&c.MessageID, &c.Emoji, &c.Count); err != nil {
			return nil, fmt.Errorf("scan reaction count: %w", err)
		}
		counts = append(counts, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count reactions: %w", err)
	}
	return counts, nil
}

func (r *reactionRepository) emojisOf(ctx context.Context, messageIDs []uuid.UUID, userID uuid.UUID) (map[uuid.UUID]Emoji, error) {
	const query = `SELECT message_id, emoji FROM chat_message_reactions WHERE message_id = ANY($1) AND user_id = $2`
	rows, err := r.db.Conn(ctx).Query(ctx, query, messageIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list own reactions: %w", err)
	}
	defer rows.Close()

	mine := map[uuid.UUID]Emoji{}
	for rows.Next() {
		var id uuid.UUID
		var emoji Emoji
		if err := rows.Scan(&id, &emoji); err != nil {
			return nil, fmt.Errorf("scan reaction: %w", err)
		}
		mine[id] = emoji
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list own reactions: %w", err)
	}
	return mine, nil
}

func (r *reactionRepository) list(ctx context.Context, f reactionFilter) ([]reactionRow, error) {
	var args database.Args
	arg := args.Add
	where := []string{
		"r.message_id = " + arg(f.MessageID),
		"NOT EXISTS (SELECT 1 FROM blocked_pairs b WHERE b.user_id = " + arg(f.ViewerID) + " AND b.other_id = r.user_id)",
		"NOT EXISTS (SELECT 1 FROM banned_users x WHERE x.id = r.user_id)",
	}
	if f.Emoji != "" {
		where = append(where, "r.emoji = "+arg(f.Emoji))
	}
	if f.After != nil {
		where = append(where, "(r.updated_at, r.id) < ("+arg(f.After.UpdatedAt)+", "+arg(f.After.ID)+")")
	}
	query := `
		SELECT r.id, r.user_id, r.emoji, r.updated_at
		FROM chat_message_reactions r
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY r.updated_at DESC, r.id DESC
		LIMIT ` + arg(f.Limit)
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list reactions: %w", err)
	}
	defer rows.Close()

	var out []reactionRow
	for rows.Next() {
		var row reactionRow
		if err := rows.Scan(&row.ID, &row.UserID, &row.Emoji, &row.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan reaction: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list reactions: %w", err)
	}
	return out, nil
}
