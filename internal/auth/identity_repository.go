package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type identityRow struct {
	UserID       uuid.UUID
	Verified     bool
	RefreshToken *string
}

type forgottenIdentityRow struct {
	ID           uuid.UUID
	RefreshToken *string
}

type identityRepository struct {
	db database.DB
}

func newIdentityRepository(db database.DB) *identityRepository {
	return &identityRepository{db: db}
}

func (r *identityRepository) get(ctx context.Context, provider Provider, subject string) (identityRow, error) {
	const query = `
		SELECT i.user_id, u.verified_at IS NOT NULL, i.apple_refresh_token
		FROM user_identities i
		JOIN users u ON u.id = i.user_id
		WHERE i.provider = $1 AND i.subject = $2 AND u.deleted_at IS NULL
		FOR NO KEY UPDATE OF i`
	var row identityRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, provider, subject).Scan(&row.UserID, &row.Verified, &row.RefreshToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return identityRow{}, errIdentityNotFound
	}
	if err != nil {
		return identityRow{}, fmt.Errorf("get identity: %w", err)
	}
	return row, nil
}

func (r *identityRepository) create(ctx context.Context, userID uuid.UUID, provider Provider, subject string, refreshToken *string) error {
	const query = `INSERT INTO user_identities (user_id, provider, subject, apple_refresh_token) VALUES ($1, $2, $3, $4)`
	_, err := r.db.Conn(ctx).Exec(ctx, query, userID, provider, subject, refreshToken)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return errIdentityRaced
	}
	if err != nil {
		return fmt.Errorf("create identity: %w", err)
	}
	return nil
}

func (r *identityRepository) setRefreshToken(ctx context.Context, provider Provider, subject, refreshToken string) error {
	const query = `UPDATE user_identities SET apple_refresh_token = $3 WHERE provider = $1 AND subject = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, provider, subject, refreshToken); err != nil {
		return fmt.Errorf("set refresh token: %w", err)
	}
	return nil
}

func (r *identityRepository) move(ctx context.Context, provider Provider, subject string, userID uuid.UUID) error {
	const query = `UPDATE user_identities SET user_id = $3 WHERE provider = $1 AND subject = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, provider, subject, userID); err != nil {
		return fmt.Errorf("move identity: %w", err)
	}
	return nil
}

func (r *identityRepository) delete(ctx context.Context, provider Provider, subject string) error {
	const query = `DELETE FROM user_identities WHERE provider = $1 AND subject = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, provider, subject); err != nil {
		return fmt.Errorf("delete identity: %w", err)
	}
	return nil
}

func (r *identityRepository) deleteForgotten(ctx context.Context, provider Provider, subject string) error {
	const query = `
		DELETE FROM user_identities i
		WHERE i.provider = $1 AND i.subject = $2
		  AND (i.user_id IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = i.user_id AND u.deleted_at IS NOT NULL))`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, provider, subject); err != nil {
		return fmt.Errorf("delete forgotten identity: %w", err)
	}
	return nil
}

func (r *identityRepository) countOtherLogins(ctx context.Context, userID uuid.UUID, provider Provider, subject string) (int, error) {
	const query = `
		SELECT (SELECT COUNT(*) FROM user_identities WHERE user_id = $1 AND (provider, subject) <> ($2, $3))
		     + (SELECT COUNT(*) FROM users WHERE id = $1 AND (email IS NOT NULL OR usos_user_id IS NOT NULL))`
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, provider, subject).Scan(&n); err != nil {
		return 0, fmt.Errorf("count other logins: %w", err)
	}
	return n, nil
}

func (r *identityRepository) listProviders(ctx context.Context, userID uuid.UUID) ([]Provider, error) {
	const query = `SELECT provider FROM user_identities WHERE user_id = $1`
	rows, err := r.db.Conn(ctx).Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list identity providers: %w", err)
	}
	defer rows.Close()
	var providers []Provider
	for rows.Next() {
		var p Provider
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("scan identity provider: %w", err)
		}
		providers = append(providers, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list identity providers: %w", err)
	}
	return providers, nil
}

func (r *identityRepository) listForgotten(ctx context.Context, limit int) ([]forgottenIdentityRow, error) {
	const query = `
		SELECT i.id, i.apple_refresh_token
		FROM user_identities i
		LEFT JOIN users u ON u.id = i.user_id
		WHERE i.user_id IS NULL OR u.deleted_at IS NOT NULL
		ORDER BY i.id
		LIMIT $1`
	rows, err := r.db.Conn(ctx).Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list forgotten identities: %w", err)
	}
	defer rows.Close()

	var items []forgottenIdentityRow
	for rows.Next() {
		var row forgottenIdentityRow
		if err := rows.Scan(&row.ID, &row.RefreshToken); err != nil {
			return nil, fmt.Errorf("scan forgotten identity: %w", err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list forgotten identities: %w", err)
	}
	return items, nil
}

func (r *identityRepository) deleteByID(ctx context.Context, id uuid.UUID) error {
	const query = `DELETE FROM user_identities WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("delete identity: %w", err)
	}
	return nil
}
