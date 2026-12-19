package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type pollVoteRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	CreatedAt time.Time
}

type pollVoteFilter struct {
	ViewerID  uuid.UUID
	MessageID uuid.UUID
	OptionID  int
	After     *pollVoteCursor
	Limit     int
}

type pollVoteCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type pollRepository struct {
	db database.DB
}

func newPollRepository(db database.DB) *pollRepository {
	return &pollRepository{db: db}
}

func (r *pollRepository) myVote(ctx context.Context, messageID, userID uuid.UUID) ([]int, error) {
	const query = `SELECT option_id FROM chat_poll_votes WHERE message_id = $1 AND user_id = $2 ORDER BY option_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, messageID, userID)
	if err != nil {
		return nil, fmt.Errorf("get poll vote: %w", err)
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan poll vote: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get poll vote: %w", err)
	}
	return ids, nil
}

func (r *pollRepository) replaceVote(ctx context.Context, messageID, userID uuid.UUID, optionIDs []int) error {
	const remove = `DELETE FROM chat_poll_votes WHERE message_id = $1 AND user_id = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, remove, messageID, userID); err != nil {
		return fmt.Errorf("delete poll vote: %w", err)
	}
	if len(optionIDs) == 0 {
		return nil
	}
	const insert = `
		INSERT INTO chat_poll_votes (message_id, user_id, option_id)
		SELECT $1, $2, unnest($3::smallint[])`
	if _, err := r.db.Conn(ctx).Exec(ctx, insert, messageID, userID, optionIDs); err != nil {
		return fmt.Errorf("create poll vote: %w", err)
	}
	return nil
}

func (r *pollRepository) deleteVotes(ctx context.Context, messageID uuid.UUID) error {
	const query = `DELETE FROM chat_poll_votes WHERE message_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, messageID); err != nil {
		return fmt.Errorf("delete poll votes: %w", err)
	}
	return nil
}

func (r *pollRepository) close(ctx context.Context, messageID uuid.UUID) (bool, error) {
	const query = `
		UPDATE chat_messages
		SET payload = jsonb_set(payload, '{closedAt}', to_jsonb(NOW()))
		WHERE id = $1 AND kind = $2 AND deleted_at IS NULL AND payload->'closedAt' = 'null'::jsonb`
	result, err := r.db.Conn(ctx).Exec(ctx, query, messageID, MessagePoll)
	if err != nil {
		return false, fmt.Errorf("close poll: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

func (r *pollRepository) counts(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID]map[int]int, error) {
	const query = `
		SELECT message_id, option_id, COUNT(*)
		FROM chat_poll_votes
		WHERE message_id = ANY($1)
		GROUP BY message_id, option_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("count poll votes: %w", err)
	}
	defer rows.Close()

	counts := map[uuid.UUID]map[int]int{}
	for rows.Next() {
		var id uuid.UUID
		var option, n int
		if err := rows.Scan(&id, &option, &n); err != nil {
			return nil, fmt.Errorf("scan poll count: %w", err)
		}
		if counts[id] == nil {
			counts[id] = map[int]int{}
		}
		counts[id][option] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count poll votes: %w", err)
	}
	return counts, nil
}

func (r *pollRepository) totals(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	const query = `
		SELECT message_id, COUNT(DISTINCT user_id)
		FROM chat_poll_votes
		WHERE message_id = ANY($1)
		GROUP BY message_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("count poll voters: %w", err)
	}
	defer rows.Close()

	totals := map[uuid.UUID]int{}
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("scan poll voters: %w", err)
		}
		totals[id] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count poll voters: %w", err)
	}
	return totals, nil
}

func (r *pollRepository) votesOf(ctx context.Context, messageIDs []uuid.UUID, userID uuid.UUID) (map[uuid.UUID][]int, error) {
	const query = `
		SELECT message_id, option_id
		FROM chat_poll_votes
		WHERE message_id = ANY($1) AND user_id = $2
		ORDER BY message_id, option_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, messageIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list poll votes: %w", err)
	}
	defer rows.Close()

	votes := map[uuid.UUID][]int{}
	for rows.Next() {
		var id uuid.UUID
		var option int
		if err := rows.Scan(&id, &option); err != nil {
			return nil, fmt.Errorf("scan poll vote: %w", err)
		}
		votes[id] = append(votes[id], option)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list poll votes: %w", err)
	}
	return votes, nil
}

func (r *pollRepository) recentVoters(ctx context.Context, messageIDs []uuid.UUID, viewerID uuid.UUID, limit int) (map[uuid.UUID][]uuid.UUID, error) {
	query := `
		SELECT message_id, user_id
		FROM (
			SELECT v.message_id, v.user_id,
				ROW_NUMBER() OVER (PARTITION BY v.message_id ORDER BY MAX(v.created_at) DESC, v.user_id) AS n
			FROM chat_poll_votes v
			WHERE v.message_id = ANY($1)
			  AND ` + auth.NotHidden("$2", "v.user_id") + `
			GROUP BY v.message_id, v.user_id
		) ranked
		WHERE n <= $3
		ORDER BY message_id, n`
	return scanVoters(ctx, r.db, "list poll voters", query, messageIDs, viewerID, limit)
}

// optionVoters is each option's latest voters, by option id, at most limit each
func (r *pollRepository) optionVoters(ctx context.Context, messageID, viewerID uuid.UUID, limit int) (map[int][]uuid.UUID, error) {
	query := `
		SELECT option_id, user_id
		FROM (
			SELECT v.option_id, v.user_id,
				ROW_NUMBER() OVER (PARTITION BY v.option_id ORDER BY v.created_at DESC, v.id DESC) AS n
			FROM chat_poll_votes v
			WHERE v.message_id = $1
			  AND ` + auth.NotHidden("$2", "v.user_id") + `
		) ranked
		WHERE n <= $3
		ORDER BY option_id, n`
	rows, err := r.db.Conn(ctx).Query(ctx, query, messageID, viewerID, limit)
	if err != nil {
		return nil, fmt.Errorf("list poll option voters: %w", err)
	}
	defer rows.Close()

	voters := map[int][]uuid.UUID{}
	for rows.Next() {
		var option int
		var userID uuid.UUID
		if err := rows.Scan(&option, &userID); err != nil {
			return nil, fmt.Errorf("scan poll option voter: %w", err)
		}
		voters[option] = append(voters[option], userID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list poll option voters: %w", err)
	}
	return voters, nil
}

func (r *pollRepository) listVotes(ctx context.Context, f pollVoteFilter) ([]pollVoteRow, error) {
	var args database.Args
	arg := args.Add
	where := []string{
		"v.message_id = " + arg(f.MessageID),
		"v.option_id = " + arg(f.OptionID),
		auth.NotHidden(arg(f.ViewerID), "v.user_id"),
	}
	if f.After != nil {
		where = append(where, "(v.created_at, v.id) < ("+arg(f.After.CreatedAt)+", "+arg(f.After.ID)+")")
	}
	query := `
		SELECT v.id, v.user_id, v.created_at
		FROM chat_poll_votes v
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY v.created_at DESC, v.id DESC
		LIMIT ` + arg(f.Limit)
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list poll votes: %w", err)
	}
	defer rows.Close()

	var out []pollVoteRow
	for rows.Next() {
		var row pollVoteRow
		if err := rows.Scan(&row.ID, &row.UserID, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan poll vote: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list poll votes: %w", err)
	}
	return out, nil
}

func scanVoters(ctx context.Context, db database.DB, what, query string, args ...any) (map[uuid.UUID][]uuid.UUID, error) {
	rows, err := db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()

	voters := map[uuid.UUID][]uuid.UUID{}
	for rows.Next() {
		var messageID, userID uuid.UUID
		if err := rows.Scan(&messageID, &userID); err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		voters[messageID] = append(voters[messageID], userID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return voters, nil
}
