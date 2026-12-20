package housing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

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

func (r *translationRepository) reviewSource(ctx context.Context, reviewID uuid.UUID) (string, error) {
	var content string
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT content FROM dorm_reviews WHERE id = $1`, reviewID).Scan(&content)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("get review text: %w", err)
	}
	return content, nil
}

func (r *translationRepository) reviewLanguages(ctx context.Context, reviewID uuid.UUID) (map[string]bool, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `SELECT language FROM dorm_review_translations WHERE review_id = $1`, reviewID)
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
func (r *translationRepository) saveReview(ctx context.Context, reviewID uuid.UUID, source, language, content string) (bool, error) {
	const query = `
		INSERT INTO dorm_review_translations (review_id, language, content)
		SELECT id, $2, $3 FROM dorm_reviews WHERE id = $1 AND content = $4 FOR SHARE
		ON CONFLICT (review_id, language) DO UPDATE SET content = EXCLUDED.content, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, reviewID, language, content, source)
	if err != nil {
		return false, fmt.Errorf("save review translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markReview(ctx context.Context, reviewID uuid.UUID, source string, language *string) error {
	const query = `UPDATE dorm_reviews SET language = $2, translated_at = NOW() WHERE id = $1 AND content = $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, reviewID, language, source); err != nil {
		return fmt.Errorf("mark review translated: %w", err)
	}
	return nil
}

func (r *translationRepository) resetReview(ctx context.Context, dormID, authorID uuid.UUID, content string) (bool, error) {
	const query = `
		UPDATE dorm_reviews SET language = NULL, translated_at = NULL
		WHERE dorm_id = $1 AND author_id = $2 AND content IS DISTINCT FROM $3
		RETURNING id`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, dormID, authorID, content).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reset review translation: %w", err)
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM dorm_review_translations WHERE review_id = $1`, id); err != nil {
		return false, fmt.Errorf("delete review translations: %w", err)
	}
	return true, nil
}

func (r *translationRepository) untranslatedReviews(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM dorm_reviews
		WHERE translated_at IS NULL AND created_at < NOW() - $1::interval
		ORDER BY created_at, id
		LIMIT $2`
	rows, err := r.db.Conn(ctx).Query(ctx, query, grace, limit)
	if err != nil {
		return nil, fmt.Errorf("list untranslated reviews: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list untranslated reviews: %w", err)
	}
	return ids, nil
}
