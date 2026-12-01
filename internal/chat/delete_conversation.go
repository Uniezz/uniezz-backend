package chat

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type deleteConversationChange struct {
	ConversationID uuid.UUID
	ForEveryone    bool
}

func (m Module) deleteConversationFor(ctx context.Context, userID uuid.UUID, c deleteConversationChange) error {
	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		locked, err := m.conversations.lockAsMember(ctx, c.ConversationID, userID)
		if err != nil {
			return err
		}
		a, err := m.conversations.access(ctx, userID, c.ConversationID)
		if err != nil {
			return err
		}
		if err := a.viewable(); err != nil {
			return err
		}

		if !c.ForEveryone {
			if err := m.members.clear(ctx, c.ConversationID, userID, locked.LastSeq); err != nil {
				return err
			}
			notes = []notification{{Event: eventConversationRemoved, Recipients: []uuid.UUID{userID}, ConversationID: c.ConversationID}}
			return nil
		}

		if a.Kind != KindDirect {
			return ErrInvalidInput
		}
		memberIDs, err := m.members.userIDs(ctx, c.ConversationID)
		if err != nil {
			return err
		}
		removed := notification{Event: eventConversationRemoved, Recipients: memberIDs, ConversationID: c.ConversationID}
		_, notes, err = m.deleteConversation(ctx, c.ConversationID, removed)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	m.publish(ctx, notes)
	return nil
}
