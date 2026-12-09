package profile

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

var _ auth.ProfileInitializer = Module{}

func (m Module) InitProfile(ctx context.Context, userID uuid.UUID, initial auth.InitialProfile) (func(), error) {
	if _, err := m.rewards.Grant(ctx, userID, rewards.ReasonWelcome, nil, nil); err != nil {
		return nil, err
	}
	var wakePush func()
	if initial.InviterID != nil {
		var err error
		if _, wakePush, err = m.RewardReferral(ctx, userID, *initial.InviterID); err != nil {
			return nil, err
		}
	}
	if err := m.programmes.insertInitial(ctx, userID, initial.Programmes); err != nil {
		return nil, err
	}
	if initial.PhotoURL == "" {
		return wakePush, nil
	}

	if err := m.jobs.Enqueue(ctx, ImportAvatarArgs{UserID: userID, SourceURL: initial.PhotoURL}); err != nil {
		return nil, err
	}
	if wakePush == nil {
		return m.jobs.Wake, nil
	}
	return func() {
		m.jobs.Wake()
		wakePush()
	}, nil
}
