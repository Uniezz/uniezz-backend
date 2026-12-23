package chat

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type memberRow struct {
	UserID   uuid.UUID
	Role     Role
	JoinedAt time.Time
}

type memberCursor struct {
	NotOwner bool      `json:"o"`
	JoinedAt time.Time `json:"j"`
	UserID   uuid.UUID `json:"u"`
}

type memberFilter struct {
	ConversationID uuid.UUID
	ViewerID       uuid.UUID
	After          *memberCursor
	Limit          int
}

type readRow struct {
	PreviousSeq int64
	LastReadSeq int64
	UnreadCount int
}

type memberRepository struct {
	db database.DB
}

func newMemberRepository(db database.DB) *memberRepository {
	return &memberRepository{db: db}
}

func (r *memberRepository) insert(ctx context.Context, conversationID uuid.UUID, userIDs []uuid.UUID, role Role, readSeq int64) error {
	const query = `
		INSERT INTO chat_members (conversation_id, user_id, role, last_read_seq)
		SELECT $1, id, $3, $4 FROM unnest($2::uuid[]) AS id`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userIDs, role, readSeq); err != nil {
		return fmt.Errorf("insert members: %w", err)
	}
	return nil
}

func (r *memberRepository) list(ctx context.Context, f memberFilter) ([]memberRow, error) {
	args := database.Args{f.ConversationID, f.ViewerID, RoleOwner}
	arg := args.Add

	where := []string{
		"m.conversation_id = $1",
		auth.NotHidden("$2", "m.user_id"),
	}
	if f.After != nil {
		where = append(where, "((m.role <> $3), m.joined_at, m.user_id) > ("+arg(f.After.NotOwner)+", "+arg(f.After.JoinedAt)+", "+arg(f.After.UserID)+")")
	}
	query := `
		SELECT m.user_id, m.role, m.joined_at
		FROM chat_members m
		WHERE ` + joinAnd(where) + `
		ORDER BY (m.role <> $3), m.joined_at, m.user_id
		LIMIT ` + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	defer rows.Close()

	var members []memberRow
	for rows.Next() {
		var m memberRow
		if err := rows.Scan(&m.UserID, &m.Role, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	return members, nil
}

func joinAnd(conditions []string) string {
	out := ""
	for i, c := range conditions {
		if i > 0 {
			out += " AND "
		}
		out += c
	}
	return out
}

func (r *memberRepository) count(ctx context.Context, conversationID uuid.UUID) (int, error) {
	const query = `SELECT COUNT(*) FROM chat_members WHERE conversation_id = $1`
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, conversationID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count members: %w", err)
	}
	return n, nil
}

func (r *memberRepository) userIDs(ctx context.Context, conversationID uuid.UUID) ([]uuid.UUID, error) {
	const query = `SELECT user_id FROM chat_members WHERE conversation_id = $1 ORDER BY user_id`
	return scanUUIDs(ctx, r.db, "list member ids", query, conversationID)
}

func (r *memberRepository) recipients(ctx context.Context, conversationID, actorID uuid.UUID) ([]uuid.UUID, error) {
	// Blocks only: a banned student has no session, so cannot be the actor.
	const query = `
		SELECT m.user_id
		FROM chat_members m
		WHERE m.conversation_id = $1
		  AND NOT EXISTS (SELECT 1 FROM blocked_pairs b WHERE b.user_id = m.user_id AND b.other_id = $2)
		ORDER BY m.user_id`
	return scanUUIDs(ctx, r.db, "list recipients", query, conversationID, actorID)
}

func (r *memberRepository) existing(ctx context.Context, conversationID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	const query = `SELECT user_id FROM chat_members WHERE conversation_id = $1 AND user_id = ANY($2) ORDER BY user_id`
	return scanUUIDs(ctx, r.db, "list existing members", query, conversationID, userIDs)
}

func (r *memberRepository) connected(ctx context.Context, viewerID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	query := `
		SELECT p.other_id
		FROM connected_pairs p
		JOIN public_profiles u ON u.id = p.other_id
		WHERE p.user_id = $1 AND p.other_id = ANY($2)
		  AND ` + auth.NotHidden("$1", "p.other_id") + `
		ORDER BY p.other_id`
	return scanUUIDs(ctx, r.db, "list connected students", query, viewerID, userIDs)
}

type candidateCursor struct {
	ID uuid.UUID `json:"i"`
}

type candidateFilter struct {
	ViewerID       uuid.UUID
	ConversationID uuid.UUID
	Words          []string
	After          *candidateCursor
	Limit          int
}

func groupableSelect(arg func(any) string, viewer string) string {
	everyone, university, adult := arg(WhoEveryone), arg(WhoUniversity), arg(adultAge)
	// A mutual follower who is not a Connection is added only when they would accept a message request from the viewer.
	return `
		SELECT p.other_id
		FROM (
			SELECT other_id FROM connected_pairs WHERE user_id = ` + viewer + `
			UNION
			SELECT f.other_id
			FROM mutual_follows f
			JOIN public_profiles o ON o.id = f.other_id
			JOIN public_profiles v ON v.id = ` + viewer + `
			LEFT JOIN chat_settings s ON s.user_id = o.id
			LEFT JOIN connection_preferences vp ON vp.user_id = v.id
			LEFT JOIN connection_preferences op ON op.user_id = o.id
			WHERE f.user_id = ` + viewer + `
			  AND (COALESCE(s.who_can_message, ` + everyone + `) = ` + everyone + ` OR (s.who_can_message = ` + university + ` AND o.university_id = v.university_id))
			  AND NOT COALESCE(
			      vp.birth_date <= CURRENT_DATE - make_interval(years => ` + adult + `)
			      AND op.birth_date > CURRENT_DATE - make_interval(years => ` + adult + `), false)
		) p
		JOIN public_profiles u ON u.id = p.other_id
		WHERE ` + auth.NotHidden(viewer, "p.other_id")
}

func (r *memberRepository) groupable(ctx context.Context, viewerID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	var args database.Args
	query := groupableSelect(args.Add, args.Add(viewerID)) + `
		  AND p.other_id = ANY(` + args.Add(userIDs) + `)
		ORDER BY p.other_id`
	return scanUUIDs(ctx, r.db, "list groupable students", query, args...)
}

func (r *memberRepository) listCandidates(ctx context.Context, f candidateFilter) ([]uuid.UUID, error) {
	var args database.Args
	arg := args.Add

	query := groupableSelect(arg, arg(f.ViewerID))
	var where []string
	for _, word := range f.Words {
		where = append(where, "u.name_search LIKE "+database.SearchPattern(arg(word)))
	}
	if f.ConversationID != uuid.Nil {
		where = append(where, "NOT EXISTS (SELECT 1 FROM chat_members m WHERE m.conversation_id = "+arg(f.ConversationID)+" AND m.user_id = p.other_id)")
	}
	if f.After != nil {
		where = append(where, "p.other_id > "+arg(f.After.ID))
	}
	if len(where) > 0 {
		query += " AND " + joinAnd(where)
	}
	query += `
		ORDER BY p.other_id
		LIMIT ` + arg(f.Limit)
	return scanUUIDs(ctx, r.db, "list group candidates", query, args...)
}

func (r *memberRepository) deleteAll(ctx context.Context, conversationID uuid.UUID) ([]uuid.UUID, error) {
	const query = `DELETE FROM chat_members WHERE conversation_id = $1 RETURNING user_id`
	return scanUUIDs(ctx, r.db, "delete members", query, conversationID)
}

func (r *memberRepository) delete(ctx context.Context, conversationID, userID uuid.UUID) error {
	const query = `DELETE FROM chat_members WHERE conversation_id = $1 AND user_id = $2`
	result, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID)
	if err != nil {
		return fmt.Errorf("delete member: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *memberRepository) longestStanding(ctx context.Context, conversationID uuid.UUID) (uuid.UUID, error) {
	const query = `
		SELECT user_id FROM chat_members
		WHERE conversation_id = $1
		ORDER BY joined_at, user_id
		LIMIT 1`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, conversationID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find longest standing member: %w", err)
	}
	return id, nil
}

func (r *memberRepository) owner(ctx context.Context, conversationID uuid.UUID) (uuid.UUID, error) {
	const query = `SELECT user_id FROM chat_members WHERE conversation_id = $1 AND role = $2`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, conversationID, RoleOwner).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find group owner: %w", err)
	}
	return id, nil
}

func (r *memberRepository) setRole(ctx context.Context, conversationID, userID uuid.UUID, role Role) error {
	const query = `UPDATE chat_members SET role = $3 WHERE conversation_id = $1 AND user_id = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID, role); err != nil {
		return fmt.Errorf("set member role: %w", err)
	}
	return nil
}

func (r *memberRepository) countUnread(ctx context.Context, conversationID, senderID uuid.UUID) error {
	// Blocks only: a banned student has no session, so cannot be the sender.
	const query = `
		UPDATE chat_members m
		SET unread_count = m.unread_count + 1
		WHERE m.conversation_id = $1 AND m.user_id <> $2
		  AND NOT EXISTS (SELECT 1 FROM blocked_pairs b WHERE b.user_id = m.user_id AND b.other_id = $2)`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, senderID); err != nil {
		return fmt.Errorf("count unread: %w", err)
	}
	return nil
}

func (r *memberRepository) markReadThrough(ctx context.Context, conversationID, userID uuid.UUID, seq int64) error {
	const query = `
		UPDATE chat_members
		SET last_read_seq = GREATEST(last_read_seq, $3), unread_count = 0
		WHERE conversation_id = $1 AND user_id = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID, seq); err != nil {
		return fmt.Errorf("advance read position: %w", err)
	}
	return nil
}

func (r *memberRepository) clear(ctx context.Context, conversationID, userID uuid.UUID, lastSeq int64) error {
	const query = `
		UPDATE chat_members
		SET cleared_seq = GREATEST(COALESCE(cleared_seq, 0), $3), last_read_seq = GREATEST(last_read_seq, $3), unread_count = 0
		WHERE conversation_id = $1 AND user_id = $2`
	result, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID, lastSeq)
	if err != nil {
		return fmt.Errorf("clear conversation: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *memberRepository) markRead(ctx context.Context, conversationID, userID uuid.UUID, seq, lastSeq int64) (*readRow, error) {
	query := `
		UPDATE chat_members m
		SET last_read_seq = GREATEST(m.last_read_seq, $3),
			unread_count = CASE WHEN GREATEST(m.last_read_seq, $3) >= $4 THEN 0 ELSE (
				SELECT COUNT(*) FROM chat_messages msg
				WHERE msg.conversation_id = m.conversation_id
				  AND msg.seq > GREATEST(m.last_read_seq, $3)
				  AND msg.sender_id IS DISTINCT FROM m.user_id
				  AND ` + messageVisible("m.user_id", "msg.sender_id") + `
			) END
		FROM chat_members old
		WHERE m.conversation_id = $1 AND m.user_id = $2
		  AND old.conversation_id = m.conversation_id AND old.user_id = m.user_id
		RETURNING old.last_read_seq, m.last_read_seq, m.unread_count`

	var read readRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, conversationID, userID, seq, lastSeq).Scan(&read.PreviousSeq, &read.LastReadSeq, &read.UnreadCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("mark read: %w", err)
	}
	return &read, nil
}

func (r *memberRepository) unreadTotals(ctx context.Context, viewerID uuid.UUID) (total, conversations int, err error) {
	args := database.Args{viewerID}
	query := `
		SELECT COALESCE(SUM(m.unread_count), 0), COUNT(*) FILTER (WHERE m.unread_count > 0)
		FROM chat_members m
		JOIN chat_conversations c ON c.id = m.conversation_id
		WHERE m.user_id = $1 AND ` + directVisible(args.Add, "$1", true)
	if err := r.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&total, &conversations); err != nil {
		return 0, 0, fmt.Errorf("count unread conversations: %w", err)
	}
	return total, conversations, nil
}

func (r *memberRepository) lockMemberships(ctx context.Context, userID uuid.UUID) error {
	const query = `SELECT conversation_id FROM chat_members WHERE user_id = $1 ORDER BY conversation_id FOR NO KEY UPDATE`
	rows, err := r.db.Conn(ctx).Query(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("lock memberships: %w", err)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("lock memberships: %w", err)
	}
	return nil
}

func (r *memberRepository) countOtherPinned(ctx context.Context, userID, conversationID uuid.UUID) (int, error) {
	args := database.Args{userID, conversationID}
	query := `
		SELECT COUNT(*) FROM chat_members m
		JOIN chat_conversations c ON c.id = m.conversation_id
		WHERE m.user_id = $1 AND m.conversation_id <> $2 AND m.pinned_at IS NOT NULL
		  AND (m.cleared_seq IS NULL OR c.last_seq > m.cleared_seq)
		  AND ` + directVisible(args.Add, "$1", true)
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count pinned conversations: %w", err)
	}
	return n, nil
}

func (r *memberRepository) setPinned(ctx context.Context, conversationID, userID uuid.UUID, pinned bool) error {
	const query = `
		UPDATE chat_members SET pinned_at = CASE WHEN $3 THEN NOW() END
		WHERE conversation_id = $1 AND user_id = $2 AND (pinned_at IS NOT NULL) <> $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID, pinned); err != nil {
		return fmt.Errorf("set pinned: %w", err)
	}
	return nil
}

func (r *memberRepository) setMuted(ctx context.Context, conversationID, userID uuid.UUID, muted bool, until *time.Time) (bool, error) {
	const query = `
		UPDATE chat_members SET muted = $3, muted_until = $4
		WHERE conversation_id = $1 AND user_id = $2 AND ($4::timestamptz IS NULL OR $4 > NOW())`
	result, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID, muted, until)
	if err != nil {
		return false, fmt.Errorf("set muted: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

func (r *memberRepository) muted(ctx context.Context, conversationID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	const query = `
		SELECT user_id FROM chat_members
		WHERE conversation_id = $1 AND user_id = ANY($2) AND muted AND (muted_until IS NULL OR muted_until > NOW())
		ORDER BY user_id`
	return scanUUIDs(ctx, r.db, "list muted members", query, conversationID, userIDs)
}

func (r *memberRepository) withEarlierUnread(ctx context.Context, conversationID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	const query = `
		SELECT user_id FROM chat_members
		WHERE conversation_id = $1 AND user_id = ANY($2) AND unread_count > 1
		ORDER BY user_id`
	return scanUUIDs(ctx, r.db, "list members with earlier unread", query, conversationID, userIDs)
}

func (r *memberRepository) countUnreadMany(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	args := database.Args{userIDs}
	query := `
		SELECT m.user_id, COALESCE(SUM(m.unread_count), 0)
		FROM chat_members m
		JOIN chat_conversations c ON c.id = m.conversation_id
		WHERE m.user_id = ANY($1) AND ` + directVisible(args.Add, "m.user_id", true) + `
		GROUP BY m.user_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("count unread messages: %w", err)
	}
	defer rows.Close()

	totals := make(map[uuid.UUID]int, len(userIDs))
	for rows.Next() {
		var id uuid.UUID
		var total int
		if err := rows.Scan(&id, &total); err != nil {
			return nil, fmt.Errorf("scan unread messages: %w", err)
		}
		totals[id] = total
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count unread messages: %w", err)
	}
	return totals, nil
}
