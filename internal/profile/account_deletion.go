package profile

import (
	"context"
	"errors"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/google/uuid"
)

const recentSignIn = 15 * time.Minute

func (m Module) deleteAccount(ctx context.Context, userID uuid.UUID, signedInAt time.Time) error {
	if m.now().Sub(signedInAt) > recentSignIn {
		return ErrReauthRequired
	}
	return m.startDeletion(ctx, userID, true)
}

var _ auth.AccountDeleter = Module{}

// DeleteAccount starts deleting an account nobody can log in to any more, such as one merged into another; auth calls it, and the team chat is not told.
func (m Module) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	return m.startDeletion(ctx, userID, false)
}

func (m Module) startDeletion(ctx context.Context, userID uuid.UUID, announce bool) error {
	var started bool
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		started, err = m.profiles.markDeleting(ctx, userID)
		if err != nil || !started {
			return err
		}
		if err := m.jobs.Enqueue(ctx, DeleteAccountArgs{UserID: userID}); err != nil || !announce {
			return err
		}
		leaver, err := m.profiles.getLeaver(ctx, userID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return m.jobs.Enqueue(ctx, AnnounceLeaverArgs{
			FirstName: leaver.FirstName, LastName: leaver.LastName, Username: leaver.Username, UniversityID: leaver.UniversityID,
		})
	})
	if err != nil {
		return err
	}

	return nil
}
