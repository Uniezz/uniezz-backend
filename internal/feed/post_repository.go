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
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type authorRow struct {
	ID           uuid.UUID
	FirstName    *string
	LastName     *string
	Username     *string
	UniversityID string
	Avatar       *media.Ref
	Roles        []auth.Role
	RoleName     *string
	Style        rewards.StudentStyle
}

type postRow struct {
	ID            uuid.UUID
	Author        authorRow
	UniversityID  string
	Type          string
	Title         string
	Content       string
	EventDate     *time.Time
	Tags          []string
	LikesCount    int
	CommentsCount int
	LikedByMe     bool
	SavedByMe     bool
	FrameHue      *int
	CreatedAt     time.Time
	EditedAt      *time.Time
	ActivityAt    time.Time
}

const postColumns = `
	SELECT p.id, p.university_id, p.type, COALESCE(tr.title, p.title), COALESCE(tr.content, p.content), p.event_date, p.tags,
		p.likes_count, p.comments_count, p.created_at, p.edited_at,
		EXISTS (SELECT 1 FROM feed_post_likes l WHERE l.post_id = p.id AND l.user_id = $1),
		EXISTS (SELECT 1 FROM feed_post_saves s WHERE s.post_id = p.id AND s.user_id = $1),
		a.id, a.first_name, a.last_name, a.username, a.university_id, avatar.kind, avatar.object_key, a.roles, a.role_name,
		st.name_hue, st.badge, st.frame, st.message_hue, p.frame_hue`

const postFrom = `
	FROM feed_posts p
	JOIN public_profiles a ON a.id = p.author_id
	LEFT JOIN ready_media avatar ON avatar.id = a.avatar_media_id
	LEFT JOIN student_styles st ON st.user_id = a.id
	LEFT JOIN feed_post_translations tr ON tr.post_id = p.id AND tr.language = $2 AND p.author_id <> $1`

const postSelect = postColumns + postFrom

func scanPost(row pgx.Row, extra ...any) (*postRow, error) {
	var p postRow
	var avatarKind, avatarKey *string
	dest := []any{&p.ID, &p.UniversityID, &p.Type, &p.Title, &p.Content, &p.EventDate, &p.Tags,
		&p.LikesCount, &p.CommentsCount, &p.CreatedAt, &p.EditedAt, &p.LikedByMe, &p.SavedByMe,
		&p.Author.ID, &p.Author.FirstName, &p.Author.LastName, &p.Author.Username, &p.Author.UniversityID, &avatarKind, &avatarKey, &p.Author.Roles, &p.Author.RoleName,
		&p.Author.Style.NameHue, &p.Author.Style.Badge, &p.Author.Style.Frame, &p.Author.Style.MessageHue, &p.FrameHue}
	err := row.Scan(append(dest, extra...)...)
	if err != nil {
		return nil, err
	}
	p.Author.Avatar = media.RefOf(avatarKind, avatarKey)
	return &p, nil
}

type postRepository struct {
	db database.DB
}

func newPostRepository(db database.DB) *postRepository {
	return &postRepository{db: db}
}

func (r *postRepository) authorUniversity(ctx context.Context, userID uuid.UUID) (string, error) {
	var university string
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT university_id FROM public_profiles WHERE id = $1`, userID).Scan(&university)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("get author university: %w", err)
	}
	return university, nil
}

type newPost struct {
	ID           uuid.UUID
	AuthorID     uuid.UUID
	UniversityID string
	Type         string
	Title        string
	Content      string
	EventDate    *time.Time
	Tags         []string
	FrameHue     *int
}

func (r *postRepository) insert(ctx context.Context, p newPost) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `
		INSERT INTO feed_posts (id, author_id, university_id, type, title, content, event_date, tags, frame_hue)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		p.ID, p.AuthorID, p.UniversityID, p.Type, p.Title, p.Content, p.EventDate, p.Tags, p.FrameHue)
	if err != nil {
		return fmt.Errorf("insert post: %w", err)
	}
	return nil
}

func (r *postRepository) attachMedia(ctx context.Context, postID uuid.UUID, position int, mediaID uuid.UUID) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `INSERT INTO feed_post_media (post_id, position, media_id) VALUES ($1, $2, $3)`, postID, position, mediaID)
	if err != nil {
		return fmt.Errorf("attach post media: %w", err)
	}
	return nil
}

func (r *postRepository) get(ctx context.Context, viewerID uuid.UUID, language translate.Language, postID uuid.UUID) (*postRow, error) {
	p, err := scanPost(r.db.Conn(ctx).QueryRow(ctx, postSelect+` WHERE p.id = $3 AND `+auth.NotHidden("$1", "p.author_id"), viewerID, language, postID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get post: %w", err)
	}
	return p, nil
}

type pageCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type postFilter struct {
	Words        []string
	ViewerID     uuid.UUID
	Language     translate.Language
	AuthorID     string
	UniversityID string
	Type         string
	From         *time.Time
	To           *time.Time
	After        *pageCursor
	Before       *pageCursor
	Limit        int
}

func postWhere(f postFilter, args *database.Args) string {
	arg := args.Add
	var where []string
	if f.ViewerID != uuid.Nil {
		where = append(where, auth.NotHidden(arg(f.ViewerID), "p.author_id"))
	}
	if f.AuthorID != "" {
		where = append(where, "p.author_id = "+arg(f.AuthorID))
	}
	switch f.UniversityID {
	case "":
	case allUniversities:
		where = append(where, "p.university_id = "+arg(allUniversities))
	default:
		where = append(where, "p.university_id IN ("+arg(f.UniversityID)+", "+arg(allUniversities)+")")
	}
	if f.Type != "" {
		where = append(where, "p.type = "+arg(f.Type))
	}
	if f.From != nil {
		where = append(where, "p.created_at >= "+arg(*f.From))
	}
	if f.To != nil {
		where = append(where, "p.created_at < "+arg(*f.To))
	}
	for _, word := range f.Words {
		pattern := database.SearchPattern(arg(word))
		// UNION lets each search branch use its own index; IN avoids duplicate posts.
		where = append(where, `p.id IN (
			SELECT id FROM feed_posts
			WHERE public.search_text(title || ' ' || content) LIKE `+pattern+`
			UNION ALL
			SELECT fp.id FROM feed_posts fp JOIN public_profiles author ON author.id = fp.author_id
			WHERE author.name_search LIKE `+pattern+`
			UNION ALL
			SELECT id FROM feed_posts WHERE university_id IN (`+auth.MatchingUniversities(pattern)+`))`)
	}
	if f.After != nil {
		where = append(where, "(p.created_at, p.id) < ("+arg(f.After.CreatedAt)+", "+arg(f.After.ID)+")")
	}
	if f.Before != nil {
		where = append(where, "(p.created_at, p.id) > ("+arg(f.Before.CreatedAt)+", "+arg(f.Before.ID)+")")
	}

	if len(where) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(where, " AND ")
}

func (r *postRepository) list(ctx context.Context, f postFilter) ([]postRow, error) {
	args := database.Args{f.ViewerID, f.Language}
	order := " DESC"
	if f.Before != nil {
		order = " ASC"
	}
	query := postSelect + postWhere(f, &args) + " ORDER BY p.created_at" + order + ", p.id" + order + " LIMIT " + args.Add(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list posts: %w", err)
	}
	defer rows.Close()

	var posts []postRow
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, fmt.Errorf("scan post: %w", err)
		}
		posts = append(posts, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list posts: %w", err)
	}
	return posts, nil
}

func (r *postRepository) listByActivity(ctx context.Context, table string, viewerID uuid.UUID, language translate.Language, after *pageCursor, limit int) ([]postRow, error) {
	args := database.Args{viewerID, language}
	where := "mine.user_id = $1 AND " + auth.NotHidden("$1", "p.author_id")
	if after != nil {
		where += " AND (mine.created_at, mine.post_id) < (" + args.Add(after.CreatedAt) + ", " + args.Add(after.ID) + ")"
	}
	query := postColumns + ", mine.created_at" + postFrom + " JOIN " + table + " mine ON mine.post_id = p.id WHERE " + where +
		" ORDER BY mine.created_at DESC, mine.post_id DESC LIMIT " + args.Add(limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", table, err)
	}
	defer rows.Close()

	var posts []postRow
	for rows.Next() {
		var at time.Time
		p, err := scanPost(rows, &at)
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", table, err)
		}
		p.ActivityAt = at
		posts = append(posts, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list %s: %w", table, err)
	}
	return posts, nil
}

func (r *postRepository) save(ctx context.Context, postID, userID uuid.UUID) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `INSERT INTO feed_post_saves (post_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, postID, userID)
	if err != nil {
		return fmt.Errorf("save post: %w", err)
	}
	return nil
}

func (r *postRepository) unsave(ctx context.Context, postID, userID uuid.UUID) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM feed_post_saves WHERE post_id = $1 AND user_id = $2`, postID, userID)
	if err != nil {
		return fmt.Errorf("unsave post: %w", err)
	}
	return nil
}

func (r *postRepository) unsaveAll(ctx context.Context, userID uuid.UUID) (int64, error) {
	tag, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM feed_post_saves WHERE user_id = $1`, userID)
	if err != nil {
		return 0, fmt.Errorf("unsave all posts: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *postRepository) mediaOf(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID][]media.Ref, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `
		SELECT pm.post_id, m.kind, m.object_key
		FROM feed_post_media pm
		JOIN ready_media m ON m.id = pm.media_id
		WHERE pm.post_id = ANY($1)
		ORDER BY pm.post_id, pm.position`, postIDs)
	if err != nil {
		return nil, fmt.Errorf("list post media: %w", err)
	}
	defer rows.Close()

	refs := map[uuid.UUID][]media.Ref{}
	for rows.Next() {
		var postID uuid.UUID
		var ref media.Ref
		if err := rows.Scan(&postID, &ref.Kind, &ref.ObjectKey); err != nil {
			return nil, fmt.Errorf("scan post media: %w", err)
		}
		refs[postID] = append(refs[postID], ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list post media: %w", err)
	}
	return refs, nil
}

type lockedPost struct {
	AuthorID uuid.UUID
	Type     string
}

func (r *postRepository) lock(ctx context.Context, postID uuid.UUID, authorID *uuid.UUID, forDelete bool) (*lockedPost, error) {
	query := `SELECT author_id, type FROM feed_posts WHERE id = $1 AND ($2::uuid IS NULL OR author_id = $2) FOR NO KEY UPDATE`
	if forDelete {
		query = `SELECT author_id, type FROM feed_posts WHERE id = $1 AND ($2::uuid IS NULL OR author_id = $2) FOR UPDATE`
	}
	var p lockedPost
	if err := r.db.Conn(ctx).QueryRow(ctx, query, postID, authorID).Scan(&p.AuthorID, &p.Type); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("lock post: %w", err)
	}
	return &p, nil
}

func (r *postRepository) lockKey(ctx context.Context, postID uuid.UUID) error {
	var id uuid.UUID
	if err := r.db.Conn(ctx).QueryRow(ctx, `SELECT id FROM feed_posts WHERE id = $1 FOR KEY SHARE`, postID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lock post: %w", err)
	}
	return nil
}

type postChange struct {
	Title     *string
	Content   *string
	EventDate *time.Time
	Tags      []string
}

func (c postChange) empty() bool {
	return c.Title == nil && c.Content == nil && c.EventDate == nil && c.Tags == nil
}

func (r *postRepository) update(ctx context.Context, postID uuid.UUID, c postChange) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `
		UPDATE feed_posts
		SET title = COALESCE($2, title),
			content = COALESCE($3, content),
			event_date = COALESCE($4, event_date),
			tags = COALESCE($5, tags),
			edited_at = NOW()
		WHERE id = $1`,
		postID, c.Title, c.Content, c.EventDate, c.Tags)
	if err != nil {
		return fmt.Errorf("update post: %w", err)
	}
	return nil
}

func (r *postRepository) mediaIDs(ctx context.Context, postID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `SELECT media_id FROM feed_post_media WHERE post_id = $1 ORDER BY position`, postID)
	if err != nil {
		return nil, fmt.Errorf("list post media ids: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list post media ids: %w", err)
	}
	return ids, nil
}

func (r *postRepository) delete(ctx context.Context, postID uuid.UUID) error {
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM feed_posts WHERE id = $1`, postID); err != nil {
		return fmt.Errorf("delete post: %w", err)
	}
	return nil
}

func (r *postRepository) idsByAuthor(ctx context.Context, authorID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `SELECT id FROM feed_posts WHERE author_id = $1 ORDER BY id`, authorID)
	if err != nil {
		return nil, fmt.Errorf("list posts by author: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list posts by author: %w", err)
	}
	return ids, nil
}

func (r *postRepository) countComments(ctx context.Context, postID uuid.UUID, delta int) (uuid.UUID, error) {
	const query = `UPDATE feed_posts SET comments_count = comments_count + $2 WHERE id = $1 RETURNING author_id`

	var authorID uuid.UUID
	if err := r.db.Conn(ctx).QueryRow(ctx, query, postID, delta).Scan(&authorID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("count comments: %w", err)
	}
	return authorID, nil
}

func (r *postRepository) visible(ctx context.Context, viewerID, postID uuid.UUID) error {
	query := `SELECT EXISTS (SELECT 1 FROM feed_posts p WHERE p.id = $2 AND ` + auth.NotHidden("$1", "p.author_id") + `)`
	var found bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, viewerID, postID).Scan(&found); err != nil {
		return fmt.Errorf("check post: %w", err)
	}
	if !found {
		return ErrNotFound
	}
	return nil
}

func (r *postRepository) reportTarget(ctx context.Context, postID uuid.UUID) (uuid.UUID, map[string]any, error) {
	var authorID uuid.UUID
	var title, content string
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT author_id, title, content FROM feed_posts WHERE id = $1`, postID).Scan(&authorID, &title, &content)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, nil, ErrNotFound
		}
		return uuid.Nil, nil, fmt.Errorf("get reported post: %w", err)
	}
	return authorID, map[string]any{"title": title, "content": content}, nil
}

func (r *postRepository) adjacent(ctx context.Context, postID uuid.UUID, f postFilter) (*PostNavigation, error) {
	var args database.Args
	where := postWhere(f, &args)
	query := `WITH filtered AS NOT MATERIALIZED (
		SELECT p.id, p.created_at FROM feed_posts p
		JOIN public_profiles a ON a.id = p.author_id` + where + `
	)
	SELECT
		(SELECT id FROM filtered WHERE (created_at, id) > (current.created_at, current.id)
		 ORDER BY created_at ASC, id ASC LIMIT 1),
		(SELECT id FROM filtered WHERE (created_at, id) < (current.created_at, current.id)
		 ORDER BY created_at DESC, id DESC LIMIT 1)
	FROM filtered current WHERE current.id = ` + args.Add(postID)
	var out PostNavigation
	if err := r.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&out.PreviousID, &out.NextID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get adjacent posts: %w", err)
	}
	return &out, nil
}

type featuredRow struct {
	ID           uuid.UUID
	Title        string
	UniversityID string
	EventDate    *time.Time
	Image        media.Ref
}

func (r *postRepository) featured(ctx context.Context, viewerID uuid.UUID, language translate.Language, limit int) ([]featuredRow, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `
		SELECT p.id, COALESCE(tr.title, p.title), p.university_id, p.event_date, image.kind, image.object_key
		FROM feed_post_weekly_likes weekly
		JOIN feed_posts p ON p.id = weekly.post_id
		LEFT JOIN feed_post_translations tr ON tr.post_id = p.id AND tr.language = $3 AND p.author_id <> $2
		JOIN public_profiles a ON a.id = p.author_id
		JOIN LATERAL (
			SELECT m.kind, m.object_key
			FROM feed_post_media pm
			JOIN ready_media m ON m.id = pm.media_id
			WHERE pm.post_id = p.id
			ORDER BY pm.position
			LIMIT 1
		) image ON true
		WHERE weekly.week = `+weekOf("NOW()")+` AND weekly.likes > 0 AND `+auth.NotHidden("$2", "p.author_id")+`
		ORDER BY weekly.likes DESC, weekly.post_created_at DESC, weekly.post_id DESC
		LIMIT $1`, limit, viewerID, language)
	if err != nil {
		return nil, fmt.Errorf("list featured posts: %w", err)
	}
	defer rows.Close()

	var out []featuredRow
	for rows.Next() {
		var f featuredRow
		if err := rows.Scan(&f.ID, &f.Title, &f.UniversityID, &f.EventDate, &f.Image.Kind, &f.Image.ObjectKey); err != nil {
			return nil, fmt.Errorf("scan featured post: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list featured posts: %w", err)
	}
	return out, nil
}

type postCardRow struct {
	Post  postRow
	Image *media.Ref
}

func (r *postRepository) chatCards(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) ([]postCardRow, error) {
	query := postColumns + `, img.kind, img.object_key` + postFrom + `
		LEFT JOIN LATERAL (
			SELECT m.kind, m.object_key
			FROM feed_post_media pm
			JOIN ready_media m ON m.id = pm.media_id
			WHERE pm.post_id = p.id
			ORDER BY pm.position
			LIMIT 1
		) img ON TRUE
		WHERE p.id = ANY($3) AND ` + auth.NotHidden("$1", "p.author_id")
	rows, err := r.db.Conn(ctx).Query(ctx, query, viewerID, translate.Original, ids)
	if err != nil {
		return nil, fmt.Errorf("list post cards: %w", err)
	}
	defer rows.Close()

	var cards []postCardRow
	for rows.Next() {
		var kind, objectKey *string
		p, err := scanPost(rows, &kind, &objectKey)
		if err != nil {
			return nil, fmt.Errorf("scan post card: %w", err)
		}
		cards = append(cards, postCardRow{Post: *p, Image: media.RefOf(kind, objectKey)})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list post cards: %w", err)
	}
	return cards, nil
}
