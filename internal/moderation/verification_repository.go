package moderation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const uniqueViolation = "23505"

type verificationRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Status    VerificationStatus
	Reason    *VerificationDeclineReason
	Note      *string
	CreatedAt time.Time
	DecidedAt *time.Time
}

type queuedVerificationRow struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	FirstName     *string
	LastName      *string
	University    string
	PhotoKind     *string
	PhotoKey      *string
	BackPhotoKind *string
	BackPhotoKey  *string
	CreatedAt     time.Time
}

type verificationDecisionFields struct {
	Status  VerificationStatus
	Reason  *VerificationDeclineReason
	Note    *string
	ActorID *uuid.UUID
}

// decidedVerificationRow is the student and the photos, now detached, of a request that was just decided.
type decidedVerificationRow struct {
	UserID      uuid.UUID
	MediaID     *uuid.UUID
	BackMediaID *uuid.UUID
}

type verificationFilter struct {
	After *verificationCursor
	Limit int
}

type verificationCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type verificationRepository struct {
	db database.DB
}

func newVerificationRepository(db database.DB) *verificationRepository {
	return &verificationRepository{db: db}
}

const verificationColumns = `id, user_id, status, reason, note, created_at, decided_at`

func scanVerification(row pgx.Row) (verificationRow, error) {
	var v verificationRow
	err := row.Scan(&v.ID, &v.UserID, &v.Status, &v.Reason, &v.Note, &v.CreatedAt, &v.DecidedAt)
	return v, err
}

func (r *verificationRepository) create(ctx context.Context, userID uuid.UUID, photos verificationPhotos) (verificationRow, error) {
	const query = `
		INSERT INTO verification_requests (user_id, media_id, back_media_id) VALUES ($1, $2, $3)
		RETURNING ` + verificationColumns
	v, err := scanVerification(r.db.Conn(ctx).QueryRow(ctx, query, userID, photos.Front, photos.Back))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return verificationRow{}, ErrVerificationPending
	}
	if err != nil {
		return verificationRow{}, fmt.Errorf("create verification request: %w", err)
	}
	return v, nil
}

func (r *verificationRepository) latest(ctx context.Context, userID uuid.UUID) (verificationRow, error) {
	const query = `
		SELECT ` + verificationColumns + ` FROM verification_requests
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 1`
	v, err := scanVerification(r.db.Conn(ctx).QueryRow(ctx, query, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return verificationRow{}, ErrNotFound
	}
	if err != nil {
		return verificationRow{}, fmt.Errorf("get verification request: %w", err)
	}
	return v, nil
}

func (r *verificationRepository) exists(ctx context.Context, id uuid.UUID) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM verification_requests WHERE id = $1)`
	var ok bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&ok); err != nil {
		return false, fmt.Errorf("check verification request: %w", err)
	}
	return ok, nil
}

func (r *verificationRepository) listPending(ctx context.Context, f verificationFilter) ([]queuedVerificationRow, error) {
	var args database.Args
	arg := args.Add
	// a literal, not a parameter, so the planner can use the partial index on pending requests
	where := []string{"v.status = 'pending'"}
	if f.After != nil {
		where = append(where, fmt.Sprintf("(v.created_at, v.id) > (%s, %s)", arg(f.After.CreatedAt), arg(f.After.ID)))
	}
	query := `
		SELECT v.id, v.user_id, p.first_name, p.last_name, p.university_id, m.kind, m.object_key, b.kind, b.object_key, v.created_at
		FROM verification_requests v
		JOIN public_profiles p ON p.id = v.user_id
		LEFT JOIN ready_media m ON m.id = v.media_id
		LEFT JOIN ready_media b ON b.id = v.back_media_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY v.created_at, v.id
		LIMIT ` + arg(f.Limit)
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list verification requests: %w", err)
	}
	defer rows.Close()

	var items []queuedVerificationRow
	for rows.Next() {
		var v queuedVerificationRow
		if err := rows.Scan(&v.ID, &v.UserID, &v.FirstName, &v.LastName, &v.University, &v.PhotoKind, &v.PhotoKey, &v.BackPhotoKind, &v.BackPhotoKey, &v.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan verification request: %w", err)
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list verification requests: %w", err)
	}
	return items, nil
}

// decide settles a pending request and detaches its photo in the same write, so the photo is deleted exactly once.
func (r *verificationRepository) decide(ctx context.Context, id uuid.UUID, f verificationDecisionFields) (decidedVerificationRow, error) {
	const query = `
		UPDATE verification_requests v
		SET status = $2, reason = $3, note = $4, decided_by = $5, decided_at = NOW(), media_id = NULL, back_media_id = NULL
		FROM (SELECT id, media_id, back_media_id FROM verification_requests WHERE id = $1 AND status = $6 FOR UPDATE) old
		WHERE v.id = old.id
		RETURNING v.user_id, old.media_id, old.back_media_id`
	var d decidedVerificationRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, id, f.Status, f.Reason, f.Note, f.ActorID, VerificationPending).Scan(&d.UserID, &d.MediaID, &d.BackMediaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return decidedVerificationRow{}, ErrVerificationDecided
	}
	if err != nil {
		return decidedVerificationRow{}, fmt.Errorf("decide verification request: %w", err)
	}
	return d, nil
}

func (r *verificationRepository) expire(ctx context.Context, olderThan time.Duration, limit int) ([]decidedVerificationRow, error) {
	const query = `
		UPDATE verification_requests v
		SET status = $4, reason = $3, decided_at = NOW(), media_id = NULL, back_media_id = NULL
		FROM (
			SELECT id, media_id, back_media_id FROM verification_requests
			WHERE status = $5 AND created_at < NOW() - $1::interval
			ORDER BY created_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		) old
		WHERE v.id = old.id
		RETURNING v.user_id, old.media_id, old.back_media_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, olderThan, limit, DeclineNotReviewed, VerificationDeclined, VerificationPending)
	if err != nil {
		return nil, fmt.Errorf("expire verification requests: %w", err)
	}
	defer rows.Close()

	var items []decidedVerificationRow
	for rows.Next() {
		var d decidedVerificationRow
		if err := rows.Scan(&d.UserID, &d.MediaID, &d.BackMediaID); err != nil {
			return nil, fmt.Errorf("scan expired verification request: %w", err)
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("expire verification requests: %w", err)
	}
	return items, nil
}

func (r *verificationRepository) pruneDecided(ctx context.Context, olderThan time.Duration) error {
	const query = `DELETE FROM verification_requests WHERE status <> $2 AND decided_at < NOW() - $1::interval`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, olderThan, VerificationPending); err != nil {
		return fmt.Errorf("prune verification requests: %w", err)
	}
	return nil
}

func (r *verificationRepository) countPending(ctx context.Context) (int, error) {
	const query = `SELECT COUNT(*) FROM verification_requests WHERE status = $1`
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, VerificationPending).Scan(&n); err != nil {
		return 0, fmt.Errorf("count verification requests: %w", err)
	}
	return n, nil
}
