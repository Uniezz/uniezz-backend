package chat

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const maxPinned = 3

type myConversationChange struct {
	ConversationID uuid.UUID
	Pinned         *bool
	Muted          *bool
	MutedUntil     *time.Time
}

func (m Module) updateMyConversation(ctx context.Context, userID uuid.UUID, c myConversationChange) (*Conversation, error) {
	if c.MutedUntil != nil && (c.Muted == nil || !*c.Muted) {
		return nil, ErrInvalidInput
	}
	if _, err := m.conversations.get(ctx, userID, c.ConversationID); err != nil {
		return nil, err
	}

	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if c.Pinned != nil {
			if *c.Pinned {
				// Locking every membership of the student serialises their pins, so two at once cannot pass the limit.
				if err := m.members.lockMemberships(ctx, userID); err != nil {
					return err
				}
				pinned, err := m.members.countOtherPinned(ctx, userID, c.ConversationID)
				if err != nil {
					return err
				}
				if pinned >= maxPinned {
					return ErrPinLimit
				}
			}
			if err := m.members.setPinned(ctx, c.ConversationID, userID, *c.Pinned); err != nil {
				return err
			}
		}
		if c.Muted == nil {
			return nil
		}
		set, err := m.members.setMuted(ctx, c.ConversationID, userID, *c.Muted, c.MutedUntil)
		if err == nil && !set {
			return ErrInvalidInput
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return m.getConversation(ctx, userID, c.ConversationID)
}
