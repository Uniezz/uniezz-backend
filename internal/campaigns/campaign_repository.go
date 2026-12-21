package campaigns

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type campaignRow struct {
	ID            uuid.UUID
	Push          bool
	Email         bool
	Texts         map[string]push.CampaignText
	ImageMediaID  *uuid.UUID
	Image         *media.Ref
	Link          *string
	UniversityIDs []string
	Status        Status
	SendAt        *time.Time
	CreatedAt     time.Time
	Stats         CampaignStats
}

type lockedRow struct {
	Status       Status
	Email        bool
	ImageMediaID *uuid.UUID
}

type campaignFields struct {
	Push          bool
	Email         bool
	Texts         map[string]push.CampaignText
	ImageMediaID  *uuid.UUID
	Link          *string
	UniversityIDs []string
}

type campaignCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type campaignRepository struct {
	db database.DB
}

func newCampaignRepository(db database.DB) *campaignRepository {
	return &campaignRepository{db: db}
}

func campaignSelect(arg func(any) string) string {
	pushes, emails := "channel = "+arg(channelPush), "channel = "+arg(channelEmail)
	return `
		SELECT c.id, c.push, c.email, c.texts, c.image_media_id, i.kind, i.object_key, c.link, c.university_ids,
			c.status, c.send_at, c.created_at,
			s.push_sent, s.push_opened, s.email_sent, s.email_delivered, s.email_opened, s.email_clicked
		FROM campaigns c
		LEFT JOIN ready_media i ON i.id = c.image_media_id
		CROSS JOIN LATERAL (
			SELECT COUNT(sent_at) FILTER (WHERE ` + pushes + `) AS push_sent,
				COUNT(opened_at) FILTER (WHERE ` + pushes + `) AS push_opened,
				COUNT(sent_at) FILTER (WHERE ` + emails + `) AS email_sent,
				COUNT(delivered_at) FILTER (WHERE ` + emails + `) AS email_delivered,
				COUNT(opened_at) FILTER (WHERE ` + emails + `) AS email_opened,
				COUNT(clicked_at) FILTER (WHERE ` + emails + `) AS email_clicked
			FROM campaign_deliveries WHERE campaign_id = c.id) s`
}

func scanCampaign(row pgx.Row) (campaignRow, error) {
	var c campaignRow
	var imageKind, imageKey *string
	err := row.Scan(&c.ID, &c.Push, &c.Email, &c.Texts, &c.ImageMediaID, &imageKind, &imageKey, &c.Link, &c.UniversityIDs,
		&c.Status, &c.SendAt, &c.CreatedAt,
		&c.Stats.PushSent, &c.Stats.PushOpened, &c.Stats.EmailSent, &c.Stats.EmailDelivered, &c.Stats.EmailOpened, &c.Stats.EmailClicked)
	c.Image = media.RefOf(imageKind, imageKey)
	return c, err
}

func (r *campaignRepository) get(ctx context.Context, id uuid.UUID) (*campaignRow, error) {
	var args database.Args
	arg := args.Add
	query := campaignSelect(arg) + ` WHERE c.id = ` + arg(id)
	c, err := scanCampaign(r.db.Conn(ctx).QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get campaign: %w", err)
	}
	return &c, nil
}

func (r *campaignRepository) list(ctx context.Context, after *campaignCursor, limit int) ([]campaignRow, error) {
	var args database.Args
	arg := args.Add
	query := campaignSelect(arg)
	if after != nil {
		query += ` WHERE (c.created_at, c.id) < (` + arg(after.CreatedAt) + `, ` + arg(after.ID) + `)`
	}
	query += ` ORDER BY c.created_at DESC, c.id DESC LIMIT ` + arg(limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	defer rows.Close()

	var campaigns []campaignRow
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, fmt.Errorf("scan campaign: %w", err)
		}
		campaigns = append(campaigns, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	return campaigns, nil
}

func (r *campaignRepository) lock(ctx context.Context, id uuid.UUID) (*lockedRow, error) {
	const query = `SELECT status, email, image_media_id FROM campaigns WHERE id = $1 FOR UPDATE`
	var c lockedRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&c.Status, &c.Email, &c.ImageMediaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock campaign: %w", err)
	}
	return &c, nil
}

func (r *campaignRepository) create(ctx context.Context, f campaignFields) (uuid.UUID, error) {
	const query = `
		INSERT INTO campaigns (push, email, texts, image_media_id, link, university_ids)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, f.Push, f.Email, f.Texts, f.ImageMediaID, f.Link, f.UniversityIDs).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("create campaign: %w", err)
	}
	return id, nil
}

func (r *campaignRepository) replace(ctx context.Context, id uuid.UUID, f campaignFields) error {
	const query = `
		UPDATE campaigns SET push = $2, email = $3, texts = $4, image_media_id = $5, link = $6, university_ids = $7
		WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id, f.Push, f.Email, f.Texts, f.ImageMediaID, f.Link, f.UniversityIDs); err != nil {
		return fmt.Errorf("replace campaign: %w", err)
	}
	return nil
}

func (r *campaignRepository) setSchedule(ctx context.Context, id uuid.UUID, sendAt *time.Time) error {
	status := StatusDraft
	if sendAt != nil {
		status = StatusScheduled
	}
	const query = `UPDATE campaigns SET status = $2, send_at = $3 WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id, status, sendAt); err != nil {
		return fmt.Errorf("schedule campaign: %w", err)
	}
	return nil
}

func (r *campaignRepository) takeDue(ctx context.Context) ([]uuid.UUID, error) {
	const query = `
		UPDATE campaigns SET status = $1
		WHERE id IN (SELECT id FROM campaigns WHERE status = $2 AND send_at <= NOW() FOR UPDATE SKIP LOCKED)
		RETURNING id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, StatusSent, StatusScheduled)
	if err != nil {
		return nil, fmt.Errorf("take due campaigns: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("take due campaigns: %w", err)
	}
	return ids, nil
}

func (r *campaignRepository) delete(ctx context.Context, id uuid.UUID) error {
	const query = `DELETE FROM campaigns WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("delete campaign: %w", err)
	}
	return nil
}
