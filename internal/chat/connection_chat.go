package chat

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) OpenConnectionChat(ctx context.Context, userID, otherID uuid.UUID) error {
	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		id, created, err := m.conversations.openDirect(ctx, userID, otherID, OriginMatch, StatusApproved)
		if err != nil {
			return err
		}
		if created {
			err = m.members.insert(ctx, id, []uuid.UUID{userID, otherID}, RoleMember, 0)
		} else {
			err = m.conversations.approve(ctx, id)
		}
		if err != nil {
			return err
		}
		if _, err := m.conversations.lock(ctx, id); err != nil {
			return err
		}
		row, err := m.writeSystemMessage(ctx, id, userID, systemConnected, map[string]any{}, nil)
		if err != nil {
			return err
		}
		notes, err = m.membershipNotifications(ctx, id, userID, row)
		return err
	})
	if err != nil {
		return err
	}
	m.publish(ctx, notes)
	return nil
}
