package chat

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

func (m Module) setColor(ctx context.Context, userID, conversationID uuid.UUID, hue, price int) (*Conversation, error) {
	if err := m.changeColor(ctx, userID, conversationID, &hue, price); err != nil {
		return nil, err
	}
	return m.getConversation(ctx, userID, conversationID)
}

func (m Module) changeColor(ctx context.Context, userID, conversationID uuid.UUID, hue *int, price int) error {
	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := m.conversations.lockAsMember(ctx, conversationID, userID); err != nil {
			return err
		}
		a, err := m.conversations.access(ctx, userID, conversationID)
		if err != nil {
			return err
		}
		if err := a.mayColor(); err != nil {
			return err
		}
		changed, err := m.conversations.setColor(ctx, conversationID, hue)
		if err != nil || !changed {
			return err
		}

		event, params := systemColorRemoved, map[string]any{}
		if hue != nil {
			event, params = systemColorChanged, map[string]any{"hue": *hue}
			if err := m.rewards.Spend(ctx, userID, rewards.SpendChatColor, &conversationID, price); err != nil {
				return colorError(err)
			}
		}
		written, err := m.writeSystemMessage(ctx, conversationID, userID, event, params, nil)
		if err != nil {
			return err
		}
		notes, err = m.membershipNotifications(ctx, conversationID, userID, written)
		return err
	})
	if err != nil {
		return err
	}
	m.publish(ctx, notes)
	return nil
}

func colorError(err error) error {
	if errors.Is(err, rewards.ErrNotEnoughCoins) {
		return ErrNotEnoughCoins
	}
	if errors.Is(err, rewards.ErrPriceChanged) {
		return ErrPriceChanged
	}
	return err
}
