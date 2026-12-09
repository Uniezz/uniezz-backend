package push

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type notificationRow struct {
	ID        uuid.UUID
	Event     Event
	ActorID   uuid.UUID
	FirstName *string
	LastName  *string
	Username  *string
	Avatar    *media.Ref
	Others    int
	PostID    *uuid.UUID
	CommentID *uuid.UUID
	CourseID  *uuid.UUID
	Preview   string
	UpdatedAt time.Time
}

type notificationFields struct {
	Event     Event
	ActorID   uuid.UUID
	GroupKey  uuid.UUID
	Others    int
	PostID    *uuid.UUID
	CommentID *uuid.UUID
	CourseID  *uuid.UUID
	Preview   string
}

type notificationFilter struct {
	UserID uuid.UUID
	After  *notificationCursor
	Limit  int
}

type notificationCursor struct {
	UpdatedAt time.Time `json:"u"`
	ID        uuid.UUID `json:"i"`
}

type notificationRepository struct {
	db database.DB
}

func newNotificationRepository(db database.DB) *notificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) upsert(ctx context.Context, userIDs []uuid.UUID, f notificationFields) (map[uuid.UUID]uuid.UUID, error) {
	const query = `
		INSERT INTO push_notifications (user_id, event, actor_id, group_key, others, post_id, comment_id, course_id, preview)
		SELECT unnest($1::uuid[]), $2, $3, $4, $5, $6, $7, $8, $9
		ON CONFLICT (user_id, event, group_key) DO UPDATE SET
			actor_id = EXCLUDED.actor_id, others = EXCLUDED.others, preview = EXCLUDED.preview
		RETURNING user_id, id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, userIDs, f.Event, f.ActorID, f.GroupKey, f.Others, f.PostID, f.CommentID, f.CourseID, f.Preview)
	if err != nil {
		return nil, fmt.Errorf("save notifications: %w", err)
	}
	defer rows.Close()

	ids := make(map[uuid.UUID]uuid.UUID, len(userIDs))
	for rows.Next() {
		var userID, id uuid.UUID
		if err := rows.Scan(&userID, &id); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		ids[userID] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("save notifications: %w", err)
	}
	return ids, nil
}

func (r *notificationRepository) list(ctx context.Context, f notificationFilter) ([]notificationRow, error) {
	var args database.Args
	arg := args.Add
	where := []string{
		"n.user_id = " + arg(f.UserID),
		"NOT EXISTS (SELECT 1 FROM blocked_pairs b WHERE b.user_id = n.user_id AND b.other_id = n.actor_id)",
		"NOT EXISTS (SELECT 1 FROM banned_users x WHERE x.id = n.actor_id)",
	}
	if f.After != nil {
		where = append(where, "(n.updated_at, n.id) < ("+arg(f.After.UpdatedAt)+", "+arg(f.After.ID)+")")
	}
	query := `
		SELECT n.id, n.event, n.actor_id, u.first_name, u.last_name, u.username, a.kind, a.object_key,
			n.others, n.post_id, n.comment_id, n.course_id, n.preview, n.updated_at
		FROM push_notifications n
		JOIN public_profiles u ON u.id = n.actor_id
		LEFT JOIN ready_media a ON a.id = u.avatar_media_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY n.updated_at DESC, n.id DESC
		LIMIT ` + arg(f.Limit)
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	var out []notificationRow
	for rows.Next() {
		var n notificationRow
		var kind, key *string
		if err := rows.Scan(&n.ID, &n.Event, &n.ActorID, &n.FirstName, &n.LastName, &n.Username, &kind, &key,
			&n.Others, &n.PostID, &n.CommentID, &n.CourseID, &n.Preview, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		n.Avatar = media.RefOf(kind, key)
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	return out, nil
}

func (r *notificationRepository) delete(ctx context.Context, userID, id uuid.UUID) error {
	const query = `DELETE FROM push_notifications WHERE id = $1 AND user_id = $2`
	result, err := r.db.Conn(ctx).Exec(ctx, query, id, userID)
	if err != nil {
		return fmt.Errorf("delete notification: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *notificationRepository) deleteAll(ctx context.Context, userID uuid.UUID) error {
	const query = `DELETE FROM push_notifications WHERE user_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("delete notifications: %w", err)
	}
	return nil
}

func (r *notificationRepository) prune(ctx context.Context, olderThan time.Duration) error {
	const query = `DELETE FROM push_notifications WHERE updated_at < NOW() - $1::interval`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, olderThan); err != nil {
		return fmt.Errorf("prune notifications: %w", err)
	}
	return nil
}
