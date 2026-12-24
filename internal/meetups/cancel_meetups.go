package meetups

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) CancelMeetups(ctx context.Context, authorID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		ids, err := m.meetups.listActive(ctx, authorID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := m.cancelMeetup(ctx, authorID, id); err != nil {
				return err
			}
		}
		return nil
	})
}
