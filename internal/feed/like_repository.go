package feed

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type likeTarget struct {
	likes   string
	column  string
	counted string
}

var (
	postLikes    = likeTarget{likes: "feed_post_likes", column: "post_id", counted: "feed_posts"}
	commentLikes = likeTarget{likes: "feed_comment_likes", column: "comment_id", counted: "feed_comments"}
)

type postLikeRow struct {
	Student authorRow
	LikedAt time.Time
}

type postLikeFilter struct {
	ViewerID uuid.UUID
	PostID   uuid.UUID
	After    *pageCursor
	Limit    int
}

type likeRepository struct {
	db database.DB
}

func newLikeRepository(db database.DB) *likeRepository {
	return &likeRepository{db: db}
}

func (r *likeRepository) add(ctx context.Context, t likeTarget, targetID, userID uuid.UUID) (*time.Time, error) {
	return r.change(ctx, "add like",
		`INSERT INTO `+t.likes+` (`+t.column+`, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING RETURNING created_at`, targetID, userID)
}

func (r *likeRepository) remove(ctx context.Context, t likeTarget, targetID, userID uuid.UUID) (*time.Time, error) {
	return r.change(ctx, "remove like",
		`DELETE FROM `+t.likes+` WHERE `+t.column+` = $1 AND user_id = $2 RETURNING created_at`, targetID, userID)
}

func (r *likeRepository) change(ctx context.Context, op, query string, targetID, userID uuid.UUID) (*time.Time, error) {
	var likedAt time.Time
	if err := r.db.Conn(ctx).QueryRow(ctx, query, targetID, userID).Scan(&likedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	return &likedAt, nil
}

func weekOf(timestamp string) string {
	return `date_trunc('week', ` + timestamp + ` AT TIME ZONE 'Europe/Warsaw')::date`
}

func (r *likeRepository) countWeekly(ctx context.Context, postID uuid.UUID, likedAt time.Time, delta int) error {
	query := `
		UPDATE feed_post_weekly_likes SET likes = likes + $3
		WHERE week = ` + weekOf("$2::timestamptz") + ` AND post_id = $1`
	if delta > 0 {
		query = `
			INSERT INTO feed_post_weekly_likes (week, post_id, post_created_at, likes)
			SELECT ` + weekOf("$2::timestamptz") + `, id, created_at, $3 FROM feed_posts
			WHERE id = $1 AND EXISTS (SELECT 1 FROM feed_post_media WHERE post_id = $1)
			ON CONFLICT (week, post_id) DO UPDATE SET likes = feed_post_weekly_likes.likes + EXCLUDED.likes`
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, query, postID, likedAt, delta); err != nil {
		return fmt.Errorf("count weekly likes: %w", err)
	}
	return nil
}

func (r *likeRepository) pruneWeeklyBeforeThisWeek(ctx context.Context) error {
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM feed_post_weekly_likes WHERE week < `+weekOf("NOW()")); err != nil {
		return fmt.Errorf("prune weekly likes: %w", err)
	}
	return nil
}

func (r *likeRepository) count(ctx context.Context, t likeTarget, targetID uuid.UUID, delta int) (int, error) {
	var count int
	err := r.db.Conn(ctx).QueryRow(ctx,
		`UPDATE `+t.counted+` SET likes_count = likes_count + $2 WHERE id = $1 RETURNING likes_count`, targetID, delta).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count likes: %w", err)
	}
	return count, nil
}

func (r *likeRepository) current(ctx context.Context, t likeTarget, targetID uuid.UUID) (int, error) {
	var count int
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT likes_count FROM `+t.counted+` WHERE id = $1`, targetID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("read likes: %w", err)
	}
	return count, nil
}

func (r *likeRepository) postIDsLikedBy(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return r.likedBy(ctx, postLikes, userID)
}

func (r *likeRepository) commentIDsLikedBy(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return r.likedBy(ctx, commentLikes, userID)
}

func (r *likeRepository) likedBy(ctx context.Context, t likeTarget, userID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `SELECT `+t.column+` FROM `+t.likes+` WHERE user_id = $1 ORDER BY `+t.column, userID)
	if err != nil {
		return nil, fmt.Errorf("list likes: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan like: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list likes: %w", err)
	}
	return ids, nil
}

func (r *likeRepository) listOfPost(ctx context.Context, f postLikeFilter) ([]postLikeRow, error) {
	var args database.Args
	arg := args.Add
	where := []string{
		"l.post_id = " + arg(f.PostID),
		auth.NotHidden(arg(f.ViewerID), "l.user_id"),
	}
	if f.After != nil {
		where = append(where, "(l.created_at, l.user_id) < ("+arg(f.After.CreatedAt)+", "+arg(f.After.ID)+")")
	}
	query := `
		SELECT l.created_at, a.id, a.first_name, a.last_name, a.username, a.university_id,
			avatar.kind, avatar.object_key, a.roles, a.role_name,
			st.name_hue, st.badge, st.frame, st.message_hue
		FROM feed_post_likes l
		JOIN public_profiles a ON a.id = l.user_id
		LEFT JOIN ready_media avatar ON avatar.id = a.avatar_media_id
		LEFT JOIN student_styles st ON st.user_id = a.id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY l.created_at DESC, l.user_id DESC
		LIMIT ` + arg(f.Limit)
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list post likes: %w", err)
	}
	defer rows.Close()

	var likes []postLikeRow
	for rows.Next() {
		var l postLikeRow
		var avatarKind, avatarKey *string
		err := rows.Scan(&l.LikedAt, &l.Student.ID, &l.Student.FirstName, &l.Student.LastName, &l.Student.Username, &l.Student.UniversityID,
			&avatarKind, &avatarKey, &l.Student.Roles, &l.Student.RoleName,
			&l.Student.Style.NameHue, &l.Student.Style.Badge, &l.Student.Style.Frame, &l.Student.Style.MessageHue)
		if err != nil {
			return nil, fmt.Errorf("scan post like: %w", err)
		}
		l.Student.Avatar = media.RefOf(avatarKind, avatarKey)
		likes = append(likes, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list post likes: %w", err)
	}
	return likes, nil
}
