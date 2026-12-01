package chat

import (
	"bytes"
	"context"
	"errors"
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/text"
	"github.com/google/uuid"
)

type editChange struct {
	MessageID uuid.UUID
	Body      string
	NoPreview bool
}

func (m Module) editMessage(ctx context.Context, userID uuid.UUID, c editChange) (*Message, error) {
	body := text.Plain(c.Body, true)
	if utf8.RuneCountInString(body) > maxBodyLength {
		return nil, ErrInvalidInput
	}
	if err := allowedText("body", body); err != nil {
		return nil, err
	}

	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.sends.Allow(ctx, userID.String()); err != nil {
			if errors.Is(err, ratelimit.ErrLimited) {
				return errors.Join(ErrRateLimited, err)
			}
			return err
		}
		row, _, a, err := m.lockMessage(ctx, userID, c.MessageID)
		if err != nil {
			return err
		}
		if row.SenderID == nil || *row.SenderID != userID {
			return ErrForbidden
		}
		if row.Kind != MessageText || row.ForwardOfID != nil || row.ForwardSender != nil {
			return ErrInvalidInput
		}
		if row.Body != nil && *row.Body == body {
			return nil
		}
		mediaIDs, err := m.messages.mediaIDs(ctx, row.ID)
		if err != nil {
			return err
		}
		if body == "" && len(mediaIDs) == 0 {
			return ErrInvalidInput
		}
		if a.Kind == KindDirect && a.Status != StatusApproved && !a.Connected && a.StartedBy != nil && *a.StartedBy == userID && hasLink(body) {
			return ErrRequestPending
		}

		var stored *string
		if body != "" {
			stored = &body
		}
		if err := m.messages.edit(ctx, row.ID, stored); err != nil {
			return err
		}
		if err := m.replacePreview(ctx, row, body, c.NoPreview); err != nil {
			return err
		}
		notes, err = m.touchMessage(ctx, row.ID)
		return err
	})
	if err != nil {
		return nil, err
	}

	m.publish(ctx, notes)
	m.jobs.Wake()
	return m.getMessage(ctx, userID, c.MessageID)
}

func (m Module) replacePreview(ctx context.Context, row *messageRow, body string, noPreview bool) error {
	var link *messageLink
	if !noPreview {
		link = firstLink(body)
	}
	var old *messageLink
	if row.Body != nil {
		old = firstLink(*row.Body)
	}
	if link != nil && old != nil && bytes.Equal(link.Hash, old.Hash) {
		return nil
	}
	if err := m.previews.deleteLink(ctx, row.ID); err != nil {
		return err
	}
	return m.queuePreview(ctx, row.ID, link)
}
