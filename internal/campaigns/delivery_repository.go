package campaigns

import (
	"context"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type channel string

const (
	channelPush  channel = "push"
	channelEmail channel = "email"
)

type emailTarget struct {
	DeliveryID uuid.UUID
	Email      string
	Language   string
}

type deliveryRepository struct {
	db database.DB
}

func newDeliveryRepository(db database.DB) *deliveryRepository {
	return &deliveryRepository{db: db}
}

func (r *deliveryRepository) create(ctx context.Context, campaignID uuid.UUID, ch channel) ([]uuid.UUID, error) {
	const query = `
		INSERT INTO campaign_deliveries (campaign_id, user_id, channel)
		SELECT c.id, u.id, $2
		FROM campaigns c
		JOIN public_profiles u ON c.university_ids = '{}' OR u.university_id = ANY(c.university_ids)
		WHERE c.id = $1
		  AND NOT EXISTS (SELECT 1 FROM banned_users b WHERE b.id = u.id)
		  AND ($2 <> $3 OR EXISTS (SELECT 1 FROM email_news_subscribers s WHERE s.user_id = u.id))
		ON CONFLICT DO NOTHING
		RETURNING id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, campaignID, string(ch), string(channelEmail))
	if err != nil {
		return nil, fmt.Errorf("create campaign deliveries: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("create campaign deliveries: %w", err)
	}
	return ids, nil
}

func (r *deliveryRepository) pendingStudents(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	const query = `SELECT user_id FROM campaign_deliveries WHERE id = ANY($1) AND sent_at IS NULL ORDER BY user_id FOR UPDATE`
	rows, err := r.db.Conn(ctx).Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("list pending students: %w", err)
	}
	students, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list pending students: %w", err)
	}
	return students, nil
}

func (r *deliveryRepository) pendingEmails(ctx context.Context, ids []uuid.UUID) ([]emailTarget, error) {
	const query = `
		SELECT d.id, e.email, l.language
		FROM campaign_deliveries d
		JOIN email_news_subscribers s ON s.user_id = d.user_id
		JOIN user_emails e ON e.id = d.user_id
		JOIN user_languages l ON l.id = d.user_id
		WHERE d.id = ANY($1) AND d.sent_at IS NULL AND e.email IS NOT NULL
		ORDER BY d.id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("list pending emails: %w", err)
	}
	targets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[emailTarget])
	if err != nil {
		return nil, fmt.Errorf("list pending emails: %w", err)
	}
	return targets, nil
}

func (r *deliveryRepository) emailOf(ctx context.Context, userID uuid.UUID) (*emailTarget, error) {
	const query = `
		SELECT e.email, l.language FROM user_emails e JOIN user_languages l ON l.id = e.id
		WHERE e.id = $1 AND e.email IS NOT NULL`
	var t emailTarget
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&t.Email, &t.Language)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get student email: %w", err)
	}
	return &t, nil
}

func (r *deliveryRepository) markSent(ctx context.Context, ids []uuid.UUID) error {
	const query = `UPDATE campaign_deliveries SET sent_at = NOW() WHERE id = ANY($1)`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, ids); err != nil {
		return fmt.Errorf("mark campaign emails sent: %w", err)
	}
	return nil
}

func (r *deliveryRepository) markPushed(ctx context.Context, campaignID uuid.UUID, userIDs []uuid.UUID) error {
	const query = `UPDATE campaign_deliveries SET sent_at = NOW() WHERE campaign_id = $1 AND user_id = ANY($2) AND channel = $3`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, campaignID, userIDs, channelPush); err != nil {
		return fmt.Errorf("mark campaign pushes sent: %w", err)
	}
	return nil
}

func (r *deliveryRepository) markPushOpened(ctx context.Context, campaignID, userID uuid.UUID) error {
	const query = `
		UPDATE campaign_deliveries SET opened_at = NOW()
		WHERE campaign_id = $1 AND user_id = $2 AND channel = $3 AND opened_at IS NULL`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, campaignID, userID, channelPush); err != nil {
		return fmt.Errorf("mark campaign opened: %w", err)
	}
	return nil
}

// markEmail records the furthest step an email reached with the steps before it, as events may come out of order or not at all.
func (r *deliveryRepository) markEmail(ctx context.Context, id uuid.UUID, opened, clicked bool) error {
	const query = `
		UPDATE campaign_deliveries SET
			delivered_at = COALESCE(delivered_at, NOW()),
			opened_at = CASE WHEN $2 THEN COALESCE(opened_at, NOW()) ELSE opened_at END,
			clicked_at = CASE WHEN $3 THEN COALESCE(clicked_at, NOW()) ELSE clicked_at END
		WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id, opened, clicked); err != nil {
		return fmt.Errorf("mark campaign email: %w", err)
	}
	return nil
}

func (r *deliveryRepository) studentOf(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	const query = `SELECT user_id FROM campaign_deliveries WHERE id = $1 AND channel = $2`
	var userID uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, id, channelEmail).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("get email recipient: %w", err)
	}
	return userID, nil
}
