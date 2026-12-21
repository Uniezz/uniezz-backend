package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/resend/resend-go/v4"
)

// deliveryTag comes back in every webhook event of the email that carries it.
const deliveryTag = "delivery"

var ErrInvalidWebhook = errors.New("invalid webhook")

type EventType string

const (
	EventDelivered  EventType = "email.delivered"
	EventOpened     EventType = "email.opened"
	EventClicked    EventType = "email.clicked"
	EventComplained EventType = "email.complained"
)

type WebhookEvent struct {
	Type       EventType
	DeliveryID string
}

type WebhookSignature struct {
	ID        string
	Timestamp string
	Signature string
}

type CampaignEmail struct {
	To             string
	Subject        string
	HTML           string
	Text           string
	DeliveryID     string
	UnsubscribeURL string
}

type batchClient interface {
	SendWithOptions(ctx context.Context, params []*resend.SendEmailRequest, options *resend.BatchSendEmailOptions) (*resend.BatchEmailResponse, error)
}

type webhookClient interface {
	Verify(options *resend.VerifyWebhookOptions) error
}

type CampaignSender struct {
	batch         batchClient
	webhooks      webhookClient
	from          string
	webhookSecret string
}

// Enabled is false without a campaign sender address: campaigns never go out from the login-code domain.
func (s *CampaignSender) Enabled() bool { return s.from != "" }

// SendBatch sends at most 100 emails. A repeated key within 24 hours sends nothing again.
func (s *CampaignSender) SendBatch(ctx context.Context, emails []CampaignEmail, key string) error {
	requests := make([]*resend.SendEmailRequest, 0, len(emails))
	for _, e := range emails {
		requests = append(requests, &resend.SendEmailRequest{
			From:    s.from,
			To:      []string{e.To},
			Subject: e.Subject,
			Html:    e.HTML,
			Text:    e.Text,
			Tags:    []resend.Tag{{Name: deliveryTag, Value: e.DeliveryID}},
			Headers: map[string]string{
				"List-Unsubscribe":      "<" + e.UnsubscribeURL + ">",
				"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
			},
		})
	}
	if _, err := s.batch.SendWithOptions(ctx, requests, &resend.BatchSendEmailOptions{IdempotencyKey: key}); err != nil {
		return fmt.Errorf("mail: send campaign batch: %w", err)
	}
	return nil
}

func (s *CampaignSender) ParseWebhook(payload []byte, signature WebhookSignature) (WebhookEvent, error) {
	err := s.webhooks.Verify(&resend.VerifyWebhookOptions{
		Payload:       string(payload),
		Headers:       resend.WebhookHeaders{Id: signature.ID, Timestamp: signature.Timestamp, Signature: signature.Signature},
		WebhookSecret: s.webhookSecret,
	})
	if err != nil {
		return WebhookEvent{}, fmt.Errorf("%w: %w", ErrInvalidWebhook, err)
	}
	var body struct {
		Type EventType `json:"type"`
		Data struct {
			Tags map[string]string `json:"tags"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return WebhookEvent{}, fmt.Errorf("%w: %w", ErrInvalidWebhook, err)
	}
	return WebhookEvent{Type: body.Type, DeliveryID: body.Data.Tags[deliveryTag]}, nil
}
