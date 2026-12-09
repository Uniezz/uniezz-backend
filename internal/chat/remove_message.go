package chat

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) RemoveContent(ctx context.Context, _ string, id uuid.UUID) (uuid.UUID, error) {
	row, err := m.removeMessage(ctx, id)
	if err != nil || row.DeletedAt != nil || row.SenderID == nil {
		return uuid.Nil, err
	}
	return *row.SenderID, nil
}

func (m Module) removeMessage(ctx context.Context, id uuid.UUID) (*messageRow, error) {
	row, err := m.messages.get(ctx, id)
	if err != nil {
		return nil, err
	}

	var released []uuid.UUID
	var notes []notification
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := m.conversations.lock(ctx, row.ConversationID); err != nil {
			return err
		}
		var err error
		if row, err = m.messages.get(ctx, id); err != nil {
			return err
		}
		released, notes, err = m.tombstone(ctx, id, nil)
		return err
	})
	if err != nil {
		return nil, err
	}

	m.releaseMedia(ctx, released)
	m.publish(ctx, notes)
	return row, nil
}
