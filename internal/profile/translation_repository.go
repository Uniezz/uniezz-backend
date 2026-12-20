package profile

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
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT language, translate_content FROM users WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&lang, &translateContent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get reading settings: %w", err)
	}
	return lang, translateContent, nil
}

func (r *translationRepository) bio(ctx context.Context, userID uuid.UUID, language string) (*string, error) {
	const query = `
		SELECT COALESCE(tr.bio, u.bio)
		FROM users u
		LEFT JOIN profile_bio_translations tr ON tr.user_id = u.id AND tr.language = $2
		WHERE u.id = $1 AND u.deleted_at IS NULL`
	var bio *string
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID, language).Scan(&bio)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get translated bio: %w", err)
	}
	return bio, nil
}

func (r *translationRepository) bioSource(ctx context.Context, userID uuid.UUID) (string, error) {
	var bio *string
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT bio FROM users WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&bio)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get bio: %w", err)
	}
	if bio == nil {
		return "", nil
	}
	return *bio, nil
}

func (r *translationRepository) bioLanguages(ctx context.Context, userID uuid.UUID) (map[string]bool, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `SELECT language FROM profile_bio_translations WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("list bio translation languages: %w", err)
	}
	langs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list bio translation languages: %w", err)
	}
	out := make(map[string]bool, len(langs))
	for _, l := range langs {
		out[l] = true
	}
	return out, nil
}

// FOR SHARE waits for an edit in flight and rechecks the bio after it commits.
func (r *translationRepository) saveBio(ctx context.Context, userID uuid.UUID, source, language, bio string) (bool, error) {
	const query = `
		INSERT INTO profile_bio_translations (user_id, language, bio)
		SELECT id, $2, $3 FROM users WHERE id = $1 AND bio = $4 FOR SHARE
		ON CONFLICT (user_id, language) DO UPDATE SET bio = EXCLUDED.bio, created_at = NOW()`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, userID, language, bio, source)
	if err != nil {
		return false, fmt.Errorf("save bio translation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *translationRepository) markBio(ctx context.Context, userID uuid.UUID, source string, language *string) error {
	const query = `UPDATE users SET bio_language = $2, bio_translated_at = NOW() WHERE id = $1 AND bio = $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID, language, source); err != nil {
		return fmt.Errorf("mark bio translated: %w", err)
	}
	return nil
}

func (r *translationRepository) resetBio(ctx context.Context, userID uuid.UUID, bio *string) (bool, error) {
	const query = `
		UPDATE users SET bio_language = NULL, bio_translated_at = NULL
		WHERE id = $1 AND bio IS DISTINCT FROM $2`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, userID, bio)
	if err != nil {
		return false, fmt.Errorf("reset bio translation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, `DELETE FROM profile_bio_translations WHERE user_id = $1`, userID); err != nil {
		return false, fmt.Errorf("delete bio translations: %w", err)
	}
	return true, nil
}

func (r *translationRepository) untranslatedBios(ctx context.Context, grace time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT id FROM users
		WHERE bio_translated_at IS NULL AND bio IS NOT NULL AND bio <> ''
		  AND created_at < NOW() - $1::interval AND deleted_at IS NULL
		ORDER BY created_at, id
		LIMIT $2`
	rows, err := r.db.Conn(ctx).Query(ctx, query, grace, limit)
	if err != nil {
		return nil, fmt.Errorf("list untranslated bios: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list untranslated bios: %w", err)
	}
	return ids, nil
}
