package meetups

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

func (m Module) RemoveContent(ctx context.Context, targetType string, id uuid.UUID) (uuid.UUID, error) {
	if targetType != reportTargetMeetup {
		return uuid.Nil, ErrNotFound
	}
	var authorID uuid.UUID
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := m.meetups.lock(ctx, id); err != nil {
			return err
		}
		row, err := m.meetups.getAny(ctx, id)
		if err != nil {
			return err
		}
		authorID = row.AuthorID
		if err := m.notifyCanceled(ctx, row); err != nil {
			return err
		}
		if err := m.meetups.delete(ctx, id); err != nil {
			return err
		}
		return m.chat.ArchiveMeetupChat(ctx, id)
	})
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, nil
	}
	return authorID, err
}
