package profile

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

var _ auth.ProfileInitializer = Module{}

func (m Module) InitProfile(ctx context.Context, userID uuid.UUID, initial auth.InitialProfile) error {
	if _, err := m.rewards.Grant(ctx, userID, rewards.ReasonWelcome, nil, nil); err != nil {
		return err
	}
	if initial.InviterID != nil {
		if _, err := m.RewardReferral(ctx, userID, *initial.InviterID); err != nil {
			return err
		}
	}
	if err := m.programmes.insertInitial(ctx, userID, initial.Programmes); err != nil {
		return err
	}
	if initial.PhotoURL == "" {
		return nil
	}
	return m.jobs.Enqueue(ctx, ImportAvatarArgs{UserID: userID, SourceURL: initial.PhotoURL})
}
