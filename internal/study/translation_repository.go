package study

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type courseText struct {
	Name        string
	Description string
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

func (r *translationRepository) text(ctx context.Context, query string, id uuid.UUID) (string, error) {
	var s string
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get source text: %w", err)
	}
	return s, nil
}

func (r *translationRepository) untranslated(ctx context.Context, query string, grace time.Duration, limit int) ([]uuid.UUID, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, query, grace, limit)
	if err != nil {
		return nil, fmt.Errorf("list untranslated text: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list untranslated text: %w", err)
	}
	return ids, nil
}

func (r *translationRepository) courseSource(ctx context.Context, courseID uuid.UUID) (courseText, error) {
	var t courseText
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT name, description FROM courses WHERE id = $1`, courseID).Scan(&t.Name, &t.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return courseText{}, ErrNotFound
	}
	if err != nil {
		return courseText{}, fmt.Errorf("get course text: %w", err)
	}
	return t, nil
}

func (r *translationRepository) courseLanguages(ctx context.Context, courseID uuid.UUID) (map[string]bool, error) {
	return r.languages(ctx, `SELECT language FROM course_translations WHERE course_id = $1`, courseID)
}

// FOR SHARE waits for an edit in flight and rechecks the text after it commits.
func (r *translationRepository) saveCourse(ctx context.Context, courseID uuid.UUID, source courseText, language string, t courseText) (bool, error) {
	const query = `
		INSERT INTO course_translations (course_id, language, name, description)
		SELECT id, $2, $3, $4 FROM courses WHERE id = $1 AND name = $5 AND description = $6 FOR SHARE
		ON CONFLICT (course_id, language) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, courseID, language, t.Name, t.Description, source.Name, source.Description)
	if err != nil {
		return false, fmt.Errorf("save course translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markCourse(ctx context.Context, courseID uuid.UUID, source courseText, language *string) error {
	const query = `UPDATE courses SET language = $2, translated_at = NOW() WHERE id = $1 AND name = $3 AND description = $4`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, courseID, language, source.Name, source.Description); err != nil {
		return fmt.Errorf("mark course translated: %w", err)
	}
	return nil
}

func (r *translationRepository) resetCourse(ctx context.Context, courseID, authorID uuid.UUID, name, description *string) (bool, error) {
	const query = `
		UPDATE courses SET language = NULL, translated_at = NULL
		WHERE id = $1 AND author_id = $2
			AND (name IS DISTINCT FROM COALESCE($3, name) OR description IS DISTINCT FROM COALESCE($4, description))`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, courseID, authorID, name, description)
	if err != nil {
		return false, fmt.Errorf("reset course translation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM course_translations WHERE course_id = $1`, courseID); err != nil {
		return false, fmt.Errorf("delete course translations: %w", err)
	}
	return true, nil
}

func (r *translationRepository) untranslatedCourses(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM courses
		WHERE translated_at IS NULL AND created_at < NOW() - $1::interval
		ORDER BY created_at, id
		LIMIT $2`
	return r.untranslated(ctx, query, grace, limit)
}

func (r *translationRepository) fileSource(ctx context.Context, fileID uuid.UUID) (string, error) {
	return r.text(ctx, `SELECT title FROM course_files WHERE id = $1`, fileID)
}

func (r *translationRepository) fileLanguages(ctx context.Context, fileID uuid.UUID) (map[string]bool, error) {
	return r.languages(ctx, `SELECT language FROM course_file_translations WHERE file_id = $1`, fileID)
}

// FOR SHARE waits for a delete in flight and rechecks the text after it commits.
func (r *translationRepository) saveFile(ctx context.Context, fileID uuid.UUID, source, language, title string) (bool, error) {
	const query = `
		INSERT INTO course_file_translations (file_id, language, title)
		SELECT id, $2, $3 FROM course_files WHERE id = $1 AND title = $4 FOR SHARE
		ON CONFLICT (file_id, language) DO UPDATE SET title = EXCLUDED.title, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, fileID, language, title, source)
	if err != nil {
		return false, fmt.Errorf("save course file translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markFile(ctx context.Context, fileID uuid.UUID, source string, language *string) error {
	const query = `UPDATE course_files SET language = $2, translated_at = NOW() WHERE id = $1 AND title = $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, fileID, language, source); err != nil {
		return fmt.Errorf("mark course file translated: %w", err)
	}
	return nil
}

func (r *translationRepository) untranslatedFiles(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM course_files
		WHERE translated_at IS NULL AND created_at < NOW() - $1::interval
		ORDER BY created_at, id
		LIMIT $2`
	return r.untranslated(ctx, query, grace, limit)
}

func (r *translationRepository) commentSource(ctx context.Context, commentID uuid.UUID) (string, error) {
	return r.text(ctx, `SELECT content FROM course_comments WHERE id = $1`, commentID)
}

func (r *translationRepository) commentLanguages(ctx context.Context, commentID uuid.UUID) (map[string]bool, error) {
	return r.languages(ctx, `SELECT language FROM course_comment_translations WHERE comment_id = $1`, commentID)
}

// FOR SHARE waits for a delete in flight and rechecks the text after it commits.
func (r *translationRepository) saveComment(ctx context.Context, commentID uuid.UUID, source, language, content string) (bool, error) {
	const query = `
		INSERT INTO course_comment_translations (comment_id, language, content)
		SELECT id, $2, $3 FROM course_comments WHERE id = $1 AND content = $4 FOR SHARE
		ON CONFLICT (comment_id, language) DO UPDATE SET content = EXCLUDED.content, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, commentID, language, content, source)
	if err != nil {
		return false, fmt.Errorf("save course comment translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markComment(ctx context.Context, commentID uuid.UUID, source string, language *string) error {
	const query = `UPDATE course_comments SET language = $2, translated_at = NOW() WHERE id = $1 AND content = $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, commentID, language, source); err != nil {
		return fmt.Errorf("mark course comment translated: %w", err)
	}
	return nil
}

func (r *translationRepository) untranslatedComments(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM course_comments
		WHERE translated_at IS NULL AND created_at < NOW() - $1::interval
		ORDER BY created_at, id
		LIMIT $2`
	return r.untranslated(ctx, query, grace, limit)
}

func (r *translationRepository) reviewSource(ctx context.Context, reviewID uuid.UUID) (string, error) {
	return r.text(ctx, `SELECT content FROM professor_reviews WHERE id = $1`, reviewID)
}

func (r *translationRepository) reviewLanguages(ctx context.Context, reviewID uuid.UUID) (map[string]bool, error) {
	return r.languages(ctx, `SELECT language FROM professor_review_translations WHERE review_id = $1`, reviewID)
}

// FOR SHARE waits for an edit in flight and rechecks the text after it commits.
func (r *translationRepository) saveReview(ctx context.Context, reviewID uuid.UUID, source, language, content string) (bool, error) {
	const query = `
		INSERT INTO professor_review_translations (review_id, language, content)
		SELECT id, $2, $3 FROM professor_reviews WHERE id = $1 AND content = $4 FOR SHARE
		ON CONFLICT (review_id, language) DO UPDATE SET content = EXCLUDED.content, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, reviewID, language, content, source)
	if err != nil {
		return false, fmt.Errorf("save professor review translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markReview(ctx context.Context, reviewID uuid.UUID, source string, language *string) error {
	const query = `UPDATE professor_reviews SET language = $2, translated_at = NOW() WHERE id = $1 AND content = $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, reviewID, language, source); err != nil {
		return fmt.Errorf("mark professor review translated: %w", err)
	}
	return nil
}

func (r *translationRepository) resetReview(ctx context.Context, professorID, authorID uuid.UUID, content string) error {
	const query = `
		UPDATE professor_reviews SET language = NULL, translated_at = NULL
		WHERE professor_id = $1 AND author_id = $2 AND content IS DISTINCT FROM $3
		RETURNING id`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, professorID, authorID, content).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reset professor review translation: %w", err)
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM professor_review_translations WHERE review_id = $1`, id); err != nil {
		return fmt.Errorf("delete professor review translations: %w", err)
	}
	return nil
}

func (r *translationRepository) untranslatedReviews(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM professor_reviews
		WHERE translated_at IS NULL AND created_at < NOW() - $1::interval
		ORDER BY created_at, id
		LIMIT $2`
	return r.untranslated(ctx, query, grace, limit)
}
