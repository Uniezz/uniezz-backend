package campaigns

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/google/uuid"
)

func (m Module) markOpened(ctx context.Context, userID, campaignID uuid.UUID) error {
	return m.deliveries.markPushOpened(ctx, campaignID, userID)
}

func (m Module) unsubscribe(ctx context.Context, deliveryID uuid.UUID) error {
	userID, err := m.deliveries.studentOf(ctx, deliveryID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.push.SetEmailNews(ctx, userID, false)
}

func (m Module) receiveWebhook(ctx context.Context, payload []byte, signature mail.WebhookSignature) error {
	event, err := m.mail.ParseWebhook(payload, signature)
	if errors.Is(err, mail.ErrInvalidWebhook) {
		return errors.Join(ErrInvalidWebhook, err)
	}
	if err != nil {
		return err
	}
	// Login codes and test emails come through the same webhook without a delivery of ours.
	id, err := uuid.Parse(event.DeliveryID)
	if err != nil {
		return nil
	}
	switch event.Type {
	case mail.EventDelivered:
		return m.deliveries.markEmail(ctx, id, false, false)
	case mail.EventOpened:
		return m.deliveries.markEmail(ctx, id, true, false)
	case mail.EventClicked:
		return m.deliveries.markEmail(ctx, id, true, true)
	case mail.EventComplained:
		return m.unsubscribe(ctx, id)
	}
	return nil
}
