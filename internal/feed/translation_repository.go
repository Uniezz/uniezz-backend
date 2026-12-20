package feed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type postText struct {
	Title   string
	Content string
}

type translationRepository struct {
	db database.DB
}

func newTranslationRepository(db database.DB) *translationRepository {
	return &translationRepository{db: db}
}

// readingSettings is the student's interface language and whether they read other students' text translated
func (r *translationRepository) readingSettings(ctx context.Context, userID uuid.UUID) (string, bool, error) {
	var lang string
	var translateContent bool
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT language, translate_content FROM user_languages WHERE id = $1`, userID).Scan(&lang, &translateContent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get reading settings: %w", err)
	}
	return lang, translateContent, nil
}

func (r *translationRepository) postSource(ctx context.Context, postID uuid.UUID) (postText, error) {
	var t postText
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT title, content FROM feed_posts WHERE id = $1`, postID).Scan(&t.Title, &t.Content)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return postText{}, ErrNotFound
		}
		return postText{}, fmt.Errorf("get post text: %w", err)
	}
	return t, nil
}

func (r *translationRepository) postLanguages(ctx context.Context, postID uuid.UUID) (map[string]bool, error) {
	return r.languages(ctx, `SELECT language FROM feed_post_translations WHERE post_id = $1`, postID)
}

func (r *translationRepository) commentLanguages(ctx context.Context, commentID uuid.UUID) (map[string]bool, error) {
	return r.languages(ctx, `SELECT language FROM feed_comment_translations WHERE comment_id = $1`, commentID)
}

func (r *translationRepository) languages(ctx context.Context, query string, id uuid.UUID) (map[string]bool, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("list translation languages: %w", err)
	}
	langs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list translation languages: %w", err)
	}
	out := make(map[string]bool, len(langs))
	for _, l := range langs {
		out[l] = true
	}
	return out, nil
}

// FOR SHARE waits for an edit in flight and rechecks the text after it commits.
func (r *translationRepository) savePost(ctx context.Context, postID uuid.UUID, source postText, language string, t postText) (bool, error) {
	const query = `
		INSERT INTO feed_post_translations (post_id, language, title, content)
		SELECT id, $2, $3, $4 FROM feed_posts WHERE id = $1 AND title = $5 AND content = $6 FOR SHARE
		ON CONFLICT (post_id, language) DO UPDATE SET title = EXCLUDED.title, content = EXCLUDED.content, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, postID, language, t.Title, t.Content, source.Title, source.Content)
	if err != nil {
		return false, fmt.Errorf("save post translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markPost(ctx context.Context, postID uuid.UUID, source postText, language *string) error {
	const query = `UPDATE feed_posts SET language = $2, translated_at = NOW() WHERE id = $1 AND title = $3 AND content = $4`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, postID, language, source.Title, source.Content); err != nil {
		return fmt.Errorf("mark post translated: %w", err)
	}
	return nil
}

func (r *translationRepository) resetPost(ctx context.Context, postID uuid.UUID, title, content *string) (bool, error) {
	const query = `
		UPDATE feed_posts SET language = NULL, translated_at = NULL
		WHERE id = $1 AND (title IS DISTINCT FROM COALESCE($2, title) OR content IS DISTINCT FROM COALESCE($3, content))`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, postID, title, content)
	if err != nil {
		return false, fmt.Errorf("reset post translation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM feed_post_translations WHERE post_id = $1`, postID); err != nil {
		return false, fmt.Errorf("delete post translations: %w", err)
	}
	return true, nil
}

func (r *translationRepository) commentSource(ctx context.Context, commentID uuid.UUID) (string, error) {
	var content string
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT content FROM feed_comments WHERE id = $1 AND deleted_at IS NULL`, commentID).Scan(&content)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("get comment text: %w", err)
	}
	return content, nil
}

// FOR SHARE waits for an edit in flight and rechecks the text after it commits.
func (r *translationRepository) saveComment(ctx context.Context, commentID uuid.UUID, source, language, content string) (bool, error) {
	const query = `
		INSERT INTO feed_comment_translations (comment_id, language, content)
		SELECT id, $2, $3 FROM feed_comments WHERE id = $1 AND content = $4 FOR SHARE
		ON CONFLICT (comment_id, language) DO UPDATE SET content = EXCLUDED.content, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, commentID, language, content, source)
	if err != nil {
		return false, fmt.Errorf("save comment translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markComment(ctx context.Context, commentID uuid.UUID, source string, language *string) error {
	const query = `UPDATE feed_comments SET language = $2, translated_at = NOW() WHERE id = $1 AND content = $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, commentID, language, source); err != nil {
		return fmt.Errorf("mark comment translated: %w", err)
	}
	return nil
}

func (r *translationRepository) resetComment(ctx context.Context, commentID uuid.UUID, content string) (bool, error) {
	const query = `
		UPDATE feed_comments SET language = NULL, translated_at = NULL
		WHERE id = $1 AND content IS DISTINCT FROM $2`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, commentID, content)
	if err != nil {
		return false, fmt.Errorf("reset comment translation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM feed_comment_translations WHERE comment_id = $1`, commentID); err != nil {
		return false, fmt.Errorf("delete comment translations: %w", err)
	}
	return true, nil
}

func (r *translationRepository) untranslatedPosts(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM feed_posts
		WHERE translated_at IS NULL AND COALESCE(edited_at, created_at) < NOW() - $1::interval
		ORDER BY COALESCE(edited_at, created_at), id
		LIMIT $2`
	rows, err := r.db.Conn(ctx).Query(ctx, query, grace, limit)
	if err != nil {
		return nil, fmt.Errorf("list untranslated posts: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list untranslated posts: %w", err)
	}
	return ids, nil
}

func (r *translationRepository) untranslatedComments(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM feed_comments
		WHERE translated_at IS NULL AND content IS NOT NULL AND COALESCE(edited_at, created_at) < NOW() - $1::interval
		ORDER BY COALESCE(edited_at, created_at), id
		LIMIT $2`
	rows, err := r.db.Conn(ctx).Query(ctx, query, grace, limit)
	if err != nil {
		return nil, fmt.Errorf("list untranslated comments: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list untranslated comments: %w", err)
	}
	return ids, nil
}
