package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	inviteCodeLength    = 7
	inviteAlphabet      = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

type User struct {
	ID           uuid.UUID
	UniversityID UniversityID
	UsosUserID   *string
	Email        *string
	FirstName    *string
	LastName     *string
	LastLoginAt  *time.Time
	InviteCode   string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type UserRepository struct {
	db database.DB
}

func NewUserRepository(db database.DB) *UserRepository {
	return &UserRepository{db: db}
}

const userColumns = `id,
					university_id,
					usos_user_id, email,
					first_name, last_name,
					last_login_at,
					invite_code,
					created_at,
					updated_at`

const upsertByUsosIDQuery = `
						INSERT INTO users (university_id, usos_user_id, email, first_name, last_name, invite_code, last_login_at, verified_at, verified_by)
						VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW(), $7)
						ON CONFLICT (university_id, usos_user_id) WHERE usos_user_id IS NOT NULL
						DO UPDATE SET
							email         = COALESCE(users.email, EXCLUDED.email),
							first_name    = CASE WHEN users.profile_names_customized THEN users.first_name ELSE COALESCE(users.first_name, EXCLUDED.first_name) END,
							last_name     = CASE WHEN users.profile_names_customized THEN users.last_name ELSE COALESCE(users.last_name, EXCLUDED.last_name) END,
							last_login_at = NOW(),
							verified_at   = COALESCE(users.verified_at, EXCLUDED.verified_at),
							verified_by   = COALESCE(users.verified_by, EXCLUDED.verified_by)
						RETURNING ` + userColumns + `, (xmax = 0)`

const upsertByEmailQuery = `
							INSERT INTO users (university_id, email, first_name, last_name, invite_code, last_login_at, verified_at, verified_by)
							VALUES ($1, $2, $3, $4, $5, NOW(), NOW(), $6)
							ON CONFLICT (university_id, LOWER(email)) WHERE email IS NOT NULL
							DO UPDATE SET
								first_name    = CASE WHEN users.profile_names_customized THEN users.first_name ELSE COALESCE(users.first_name, EXCLUDED.first_name) END,
								last_name     = CASE WHEN users.profile_names_customized THEN users.last_name ELSE COALESCE(users.last_name, EXCLUDED.last_name) END,
								last_login_at = NOW(),
								verified_at   = COALESCE(users.verified_at, EXCLUDED.verified_at),
								verified_by   = COALESCE(users.verified_by, EXCLUDED.verified_by)
							RETURNING ` + userColumns + `, (xmax = 0)`

func (r *UserRepository) Upsert(ctx context.Context, id Identity) (*User, error) {
	u, _, err := r.upsert(ctx, id)
	return u, err
}

func (r *UserRepository) upsert(ctx context.Context, id Identity) (*User, bool, error) {
	for {
		inviteCode, err := generateInviteCode()
		if err != nil {
			return nil, false, fmt.Errorf("generate invite code: %w", err)
		}

		var row pgx.Row
		if id.UsosUserID != "" {
			row = r.db.Conn(ctx).QueryRow(ctx, upsertByUsosIDQuery,
				id.UniversityID, id.UsosUserID, nullIfEmpty(id.Email), nullIfEmpty(id.FirstName), nullIfEmpty(id.LastName), inviteCode, VerifiedByUsos)
		} else {
			row = r.db.Conn(ctx).QueryRow(ctx, upsertByEmailQuery,
				id.UniversityID, id.Email, nullIfEmpty(id.FirstName), nullIfEmpty(id.LastName), inviteCode, VerifiedByEmail)
		}

		var u User
		var created bool
		err = row.Scan(
			&u.ID,
			&u.UniversityID,
			&u.UsosUserID,
			&u.Email,
			&u.FirstName,
			&u.LastName,
			&u.LastLoginAt,
			&u.InviteCode,
			&u.CreatedAt,
			&u.UpdatedAt,
			&created,
		)
		if err == nil {
			return &u, created, nil
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == uniqueViolation && postgresError.ConstraintName == "uq_users_invite_code" {
			continue
		}
		return nil, false, fmt.Errorf("upsert user: %w", err)
	}
}

func generateInviteCode() (string, error) {
	code := make([]byte, inviteCodeLength)
	for i := range code {
		index, err := rand.Int(rand.Reader, big.NewInt(int64(len(inviteAlphabet))))
		if err != nil {
			return "", err
		}
		code[i] = inviteAlphabet[index.Int64()]
	}
	return string(code), nil
}

func validInviteCode(code string) bool {
	if len(code) != inviteCodeLength {
		return false
	}
	for _, char := range code {
		if !strings.ContainsRune(inviteAlphabet, char) {
			return false
		}
	}
	return true
}

func (r *UserRepository) inviter(ctx context.Context, code string, userID uuid.UUID) (uuid.UUID, error) {
	const query = `
		SELECT id FROM users
		WHERE invite_code = $1 AND deleted_at IS NULL
			AND id <> $2 AND invited_by IS DISTINCT FROM $2`
	var inviterID uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, code, userID).Scan(&inviterID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrInvalidReferralCode
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("get invite owner: %w", err)
	}
	return inviterID, nil
}

func (r *UserRepository) setInviter(ctx context.Context, userID, inviterID uuid.UUID, window time.Duration) (bool, error) {
	const query = `
		UPDATE users SET invited_by = $2
		WHERE id = $1 AND deleted_at IS NULL AND invited_by IS NULL
			AND created_at > NOW() - $3::interval`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, userID, inviterID, window)
	if err != nil {
		return false, fmt.Errorf("set inviter: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *UserRepository) inviterState(ctx context.Context, userID uuid.UUID, window time.Duration) (*uuid.UUID, bool, error) {
	const query = `
		SELECT invited_by, created_at > NOW() - $2::interval
		FROM users WHERE id = $1 AND deleted_at IS NULL`
	var inviterID *uuid.UUID
	var isOpen bool
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID, window).Scan(&inviterID, &isOpen)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, ErrSessionNotFound
	}
	if err != nil {
		return nil, false, fmt.Errorf("get inviter: %w", err)
	}
	return inviterID, isOpen, nil
}

func (r *UserRepository) inviteCode(ctx context.Context, userID uuid.UUID) (string, error) {
	var code string
	err := r.db.Conn(ctx).QueryRow(ctx,
		`SELECT invite_code FROM users WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSessionNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get invite code: %w", err)
	}
	return code, nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (r *UserRepository) createUnverified(ctx context.Context, universityID UniversityID, firstName, lastName string) (uuid.UUID, error) {
	const query = `
		INSERT INTO users (university_id, first_name, last_name, invite_code, last_login_at)
		VALUES ($1, $2, $3, $4, NOW())
		RETURNING id`
	for {
		inviteCode, err := generateInviteCode()
		if err != nil {
			return uuid.Nil, fmt.Errorf("generate invite code: %w", err)
		}
		var id uuid.UUID
		err = r.db.Conn(ctx).QueryRow(ctx, query, universityID, nullIfEmpty(firstName), nullIfEmpty(lastName), inviteCode).Scan(&id)
		if err == nil {
			return id, nil
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == uniqueViolation && postgresError.ConstraintName == "uq_users_invite_code" {
			continue
		}
		return uuid.Nil, fmt.Errorf("create user: %w", err)
	}
}

func (r *UserRepository) touchLogin(ctx context.Context, id uuid.UUID) error {
	const query = `UPDATE users SET last_login_at = NOW() WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("touch login: %w", err)
	}
	return nil
}

// attach verifies an unverified account with a university login; it returns false when the account was already verified.
func (r *UserRepository) attach(ctx context.Context, userID uuid.UUID, id Identity, by VerifiedBy) (bool, error) {
	const query = `
		UPDATE users SET
			university_id = $2,
			usos_user_id  = $3,
			email         = COALESCE($4, email),
			first_name    = CASE WHEN profile_names_customized THEN first_name ELSE COALESCE(first_name, $5) END,
			last_name     = CASE WHEN profile_names_customized THEN last_name ELSE COALESCE(last_name, $6) END,
			verified_at   = NOW(),
			verified_by   = $7
		WHERE id = $1 AND verified_at IS NULL AND deleted_at IS NULL`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, userID, id.UniversityID, nullIfEmpty(id.UsosUserID), nullIfEmpty(id.Email),
		nullIfEmpty(id.FirstName), nullIfEmpty(id.LastName), by)
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == uniqueViolation {
		return false, ErrAlreadyRegistered
	}
	if err != nil {
		return false, fmt.Errorf("attach identity: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// setVerified returns false when the student was already verified.
func (r *UserRepository) setVerified(ctx context.Context, userID uuid.UUID, by VerifiedBy) (bool, error) {
	const query = `
		UPDATE users SET verified_at = NOW(), verified_by = $2
		WHERE id = $1 AND deleted_at IS NULL AND verified_at IS NULL`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, userID, by)
	if err != nil {
		return false, fmt.Errorf("set verified: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *UserRepository) unsetVerified(ctx context.Context, userID uuid.UUID) error {
	const query = `
		UPDATE users SET
			verified_at = CASE WHEN verified_by = $2 THEN NULL ELSE verified_at END,
			verified_by = CASE WHEN verified_by = $2 THEN NULL ELSE verified_by END
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING verified_by`
	var by *string
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID, VerifiedByDocument).Scan(&by)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("unset verified: %w", err)
	}
	if by != nil {
		return ErrVerifiedByUniversity
	}
	return nil
}

func (r *UserRepository) isVerified(ctx context.Context, userID uuid.UUID) (bool, error) {
	const query = `SELECT verified_at IS NOT NULL FROM users WHERE id = $1 AND deleted_at IS NULL`
	var verified bool
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&verified)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrUserNotFound
	}
	if err != nil {
		return false, fmt.Errorf("get verified: %w", err)
	}
	return verified, nil
}

func (r *UserRepository) listInactiveUnverified(ctx context.Context, inactiveAfter time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		SELECT u.id FROM users u
		WHERE u.verified_at IS NULL AND u.deleted_at IS NULL AND u.created_at < NOW() - $1::interval
		  AND NOT EXISTS (SELECT 1 FROM sessions s WHERE s.user_id = u.id AND s.expires_at > NOW() - $1::interval)
		ORDER BY u.created_at, u.id
		LIMIT $2`
	rows, err := r.db.Conn(ctx).Query(ctx, query, inactiveAfter, limit)
	if err != nil {
		return nil, fmt.Errorf("list inactive unverified users: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan user id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list inactive unverified users: %w", err)
	}
	return ids, nil
}
