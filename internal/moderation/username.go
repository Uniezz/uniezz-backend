package moderation

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/google/uuid"
)

func (m Module) resetUsername(ctx context.Context, actorID, userID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		err := m.profiles.ResetUsername(ctx, userID)
		if errors.Is(err, profile.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return m.actions.create(ctx, actorID, ActionResetUsername, userID)
	})
}
