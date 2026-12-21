package campaigns

import (
	"context"
	"errors"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/text"
	"github.com/google/uuid"
)

// scheduleGrace accepts a time picked just before it passed.
const scheduleGrace = time.Minute

type campaignChange struct {
	Push          bool
	Email         bool
	Texts         map[string]push.CampaignText
	ImageMediaID  *uuid.UUID
	Link          *string
	UniversityIDs []string
}

func (c campaignChange) fields() (campaignFields, error) {
	texts, err := cleanTexts(c.Texts)
	if err != nil {
		return campaignFields{}, err
	}
	if err := checkLink(c.Link); err != nil {
		return campaignFields{}, err
	}
	if !c.Push && !c.Email {
		return campaignFields{}, ErrInvalidInput
	}
	return campaignFields{Push: c.Push, Email: c.Email, Texts: texts, ImageMediaID: c.ImageMediaID, Link: c.Link, UniversityIDs: text.NonNil(c.UniversityIDs)}, nil
}

func (m Module) createCampaign(ctx context.Context, userID uuid.UUID, c campaignChange) (*Campaign, error) {
	fields, err := c.fields()
	if err != nil {
		return nil, err
	}
	if err := m.checkImage(ctx, userID, nil, c.ImageMediaID); err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.swapImage(ctx, userID, nil, c.ImageMediaID); err != nil {
			return err
		}
		id, err = m.campaigns.create(ctx, fields)
		return err
	})
	if err != nil {
		return nil, err
	}
	return m.campaign(ctx, id)
}

func (m Module) replaceCampaign(ctx context.Context, userID, id uuid.UUID, c campaignChange) (*Campaign, error) {
	fields, err := c.fields()
	if err != nil {
		return nil, err
	}
	current, err := m.campaigns.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := m.checkImage(ctx, userID, current.ImageMediaID, c.ImageMediaID); err != nil {
		return nil, err
	}
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		locked, err := m.campaigns.lock(ctx, id)
		if err != nil {
			return err
		}
		if locked.Status != StatusDraft {
			return ErrNotDraft
		}
		if err := m.swapImage(ctx, userID, locked.ImageMediaID, c.ImageMediaID); err != nil {
			return err
		}
		return m.campaigns.replace(ctx, id, fields)
	})
	if err != nil {
		return nil, err
	}
	return m.campaign(ctx, id)
}

func (m Module) deleteCampaign(ctx context.Context, id uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		locked, err := m.campaigns.lock(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if locked.Status != StatusDraft {
			return ErrNotDraft
		}
		if err := m.campaigns.delete(ctx, id); err != nil {
			return err
		}
		if locked.ImageMediaID == nil {
			return nil
		}
		return m.media.MarkDeletingMany(ctx, []uuid.UUID{*locked.ImageMediaID})
	})
}

func (m Module) scheduleCampaign(ctx context.Context, id uuid.UUID, sendAt *time.Time) (*Campaign, error) {
	at := time.Now()
	if sendAt != nil {
		if sendAt.Before(at.Add(-scheduleGrace)) {
			return nil, ErrInvalidInput
		}
		at = *sendAt
	}
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		locked, err := m.campaigns.lock(ctx, id)
		if err != nil {
			return err
		}
		if locked.Status == StatusSent {
			return ErrSent
		}
		if locked.Email && !m.mail.Enabled() {
			return ErrEmailDisabled
		}
		return m.campaigns.setSchedule(ctx, id, &at)
	})
	if err != nil {
		return nil, err
	}
	return m.campaign(ctx, id)
}

func (m Module) unscheduleCampaign(ctx context.Context, id uuid.UUID) (*Campaign, error) {
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		locked, err := m.campaigns.lock(ctx, id)
		if err != nil {
			return err
		}
		if locked.Status == StatusSent {
			return ErrSent
		}
		return m.campaigns.setSchedule(ctx, id, nil)
	})
	if err != nil {
		return nil, err
	}
	return m.campaign(ctx, id)
}

func (m Module) testCampaign(ctx context.Context, userID, id uuid.UUID) error {
	row, err := m.campaigns.get(ctx, id)
	if err != nil {
		return err
	}
	if row.Email && !m.mail.Enabled() {
		return ErrEmailDisabled
	}
	content := m.content(ctx, *row)
	if row.Email {
		to, err := m.deliveries.emailOf(ctx, userID)
		if err != nil {
			return err
		}
		if to != nil {
			email, err := m.email(content, emailTarget{DeliveryID: uuid.New(), Email: to.Email, Language: to.Language})
			if err != nil {
				return err
			}
			if err := m.mail.SendBatch(ctx, []mail.CampaignEmail{email}, "campaign-test-"+email.DeliveryID); err != nil {
				return err
			}
		}
	}
	if row.Push {
		return m.push.TestCampaign(ctx, content, userID)
	}
	return nil
}

func (m Module) campaign(ctx context.Context, id uuid.UUID) (*Campaign, error) {
	row, err := m.campaigns.get(ctx, id)
	if err != nil {
		return nil, err
	}
	c := m.toCampaign(ctx, *row)
	return &c, nil
}

func (m Module) listCampaigns(ctx context.Context, cursor string, limit int) ([]Campaign, *string, error) {
	var after *campaignCursor
	if cursor != "" {
		after = &campaignCursor{}
		if err := httpapi.DecodeCursor(cursor, after); err != nil {
			return nil, nil, err
		}
	}
	rows, err := m.campaigns.list(ctx, after, limit+1)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, limit, func(last campaignRow) any {
		return campaignCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	items := make([]Campaign, 0, len(rows))
	for _, row := range rows {
		items = append(items, m.toCampaign(ctx, row))
	}
	return items, next, nil
}

func (m Module) toCampaign(ctx context.Context, row campaignRow) Campaign {
	return Campaign{
		ID: row.ID, Push: row.Push, Email: row.Email, Texts: row.Texts, ImageMediaID: row.ImageMediaID,
		ImageURL: m.media.URLOrNil(ctx, row.Image), Link: row.Link, UniversityIDs: text.NonNil(row.UniversityIDs),
		Status: row.Status, SendAt: row.SendAt, Stats: row.Stats, CreatedAt: row.CreatedAt,
	}
}

func (m Module) content(ctx context.Context, row campaignRow) push.Campaign {
	return push.Campaign{ID: row.ID, Texts: row.Texts, Link: row.Link, ImageURL: m.media.URLOrNil(ctx, row.Image)}
}

func (m Module) checkImage(ctx context.Context, userID uuid.UUID, current, next *uuid.UUID) error {
	if next == nil || (current != nil && *current == *next) {
		return nil
	}
	return imageError(m.media.CheckUpload(ctx, *next, userID, media.KindCampaign))
}

func (m Module) swapImage(ctx context.Context, userID uuid.UUID, current, next *uuid.UUID) error {
	if current != nil && next != nil && *current == *next {
		return nil
	}
	if next != nil {
		if err := m.media.MarkReady(ctx, *next, userID, media.KindCampaign); err != nil {
			return imageError(err)
		}
	}
	if current == nil {
		return nil
	}
	return m.media.MarkDeletingMany(ctx, []uuid.UUID{*current})
}

func imageError(err error) error {
	if errors.Is(err, media.ErrNotFound) || errors.Is(err, media.ErrUploadMismatch) {
		return errors.Join(ErrInvalidImage, err)
	}
	return err
}
