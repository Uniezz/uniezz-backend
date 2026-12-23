package meetups

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

func (m Module) RemoveContent(ctx context.Context, targetType string, id uuid.UUID) (uuid.UUID, error) {
	authorID, _, err := m.ReportTarget(ctx, uuid.Nil, targetType, id)
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	return authorID, m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.meetups.delete(ctx, id); err != nil {
			return err
		}
		return m.chat.ArchiveMeetupChat(ctx, id)
	})
}
