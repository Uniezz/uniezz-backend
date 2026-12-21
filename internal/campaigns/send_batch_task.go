package campaigns

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

type SendBatchArgs struct {
	CampaignID  uuid.UUID   `json:"campaignId"`
	Channel     channel     `json:"channel"`
	DeliveryIDs []uuid.UUID `json:"deliveryIds"`
}

func (SendBatchArgs) Kind() string { return "campaigns.send-batch.v1" }

func (m Module) sendBatch(ctx context.Context, args SendBatchArgs) error {
	row, err := m.campaigns.get(ctx, args.CampaignID)
	if err != nil {
		return err
	}
	content := m.content(ctx, *row)
	if args.Channel == channelEmail {
		return m.sendEmails(ctx, content, args.DeliveryIDs)
	}
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		students, err := m.deliveries.pendingStudents(ctx, args.DeliveryIDs)
		if err != nil || len(students) == 0 {
			return err
		}
		reached, err := m.push.NotifyCampaign(ctx, content, students)
		if err != nil {
			return err
		}
		return m.deliveries.markPushed(ctx, args.CampaignID, reached)
	})
}

func (m Module) sendEmails(ctx context.Context, content push.Campaign, deliveryIDs []uuid.UUID) error {
	targets, err := m.deliveries.pendingEmails(ctx, deliveryIDs)
	if err != nil || len(targets) == 0 {
		return err
	}
	emails := make([]mail.CampaignEmail, 0, len(targets))
	ids := make([]uuid.UUID, 0, len(targets))
	key := content.ID
	for _, t := range targets {
		email, err := m.email(content, t)
		if err != nil {
			return err
		}
		emails = append(emails, email)
		ids = append(ids, t.DeliveryID)
		key = uuid.NewSHA1(key, t.DeliveryID[:])
	}
	// The key covers exactly these recipients: a retry after a lost answer sends nothing twice.
	if err := m.mail.SendBatch(ctx, emails, "campaign-"+key.String()); err != nil {
		return err
	}
	return m.deliveries.markSent(ctx, ids)
}
