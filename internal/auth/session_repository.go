package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Session struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	TokenHash   []byte
	ExpiresAt   time.Time
	CreatedAt   time.Time
	Roles       []Role
	Permissions []Permission
	Verified    bool
}

type SessionRepository struct {
	db database.DB
}

func NewSessionRepository(db database.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

func (r *SessionRepository) CreateSession(ctx context.Context, userID uuid.UUID, tokenHash []byte, expiresAt time.Time) (*Session, error) {
	const query = `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		SELECT $1, $2, $3
		WHERE NOT EXISTS (SELECT 1 FROM users WHERE id = $1 AND banned_at IS NOT NULL)
		RETURNING id, user_id, token_hash, expires_at, created_at;
		`

	var s Session
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID, tokenHash, expiresAt).Scan(
		&s.ID,
		&s.UserID,
		&s.TokenHash,
		&s.ExpiresAt,
		&s.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrBanned
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("session token collision: %w", err)
		}
		return nil, fmt.Errorf("failed to insert session: %w", err)
	}

	return &s, nil
}

func (r *SessionRepository) GetActiveSessionByHash(
	ctx context.Context,
	tokenHash []byte,
) (*Session, error) {
	const query = `
		SELECT s.id, s.user_id, s.token_hash, s.expires_at, s.created_at,
			ARRAY(SELECT r.role FROM user_roles r WHERE r.user_id = s.user_id AND r.role = ANY($2) ORDER BY r.role),
			COALESCE((SELECT ro.permissions FROM user_roles r JOIN roles ro ON ro.key = r.role WHERE r.user_id = s.user_id), '{}'),
			u.verified_at IS NOT NULL
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW() AND u.deleted_at IS NULL AND u.banned_at IS NULL;
	`

	var s Session
	err := r.db.Conn(ctx).QueryRow(ctx, query, tokenHash, []Role{RoleModerator, RoleAdmin}).Scan(
		&s.ID,
		&s.UserID,
		&s.TokenHash,
		&s.ExpiresAt,
		&s.CreatedAt,
		&s.Roles,
		&s.Permissions,
		&s.Verified,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, fmt.Errorf("failed to query active session: %w", err)
	}

	return &s, nil
}

func (r *SessionRepository) ExtendSession(ctx context.Context, id uuid.UUID, expiresAt time.Time) error {
	const query = `UPDATE sessions SET expires_at = $2 WHERE id = $1 AND expires_at < $2`

	if _, err := r.db.Conn(ctx).Exec(ctx, query, id, expiresAt); err != nil {
		return fmt.Errorf("failed to extend session: %w", err)
	}
	return nil
}
