package profile

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) completeOnboarding(ctx context.Context, userID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		marked, err := m.profiles.markOnboarded(ctx, userID)
		if err != nil {
			return err
		}
		if marked {
			if err := m.jobs.Enqueue(ctx, AnnounceNewcomerArgs{UserID: userID}); err != nil {
				return err
			}
			return m.groups.JoinAutoGroups(ctx, userID, nil)
		}
		onboarded, err := m.profiles.isOnboarded(ctx, userID)
		if err != nil {
			return err
		}
		if !onboarded {
			return ErrUsernameRequired
		}
		return nil
	})
}
