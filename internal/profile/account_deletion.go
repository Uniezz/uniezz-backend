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
	return m.DeleteAccount(ctx, userID)
}

var _ auth.AccountDeleter = Module{}

// DeleteAccount starts deleting a student's account; auth calls it for accounts nobody can log in to any more.
func (m Module) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	var started bool
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		started, err = m.profiles.markDeleting(ctx, userID)
		if err != nil || !started {
			return err
		}
		if err := m.jobs.Enqueue(ctx, DeleteAccountArgs{UserID: userID}); err != nil {
			return err
		}
		leaver, err := m.profiles.getLeaver(ctx, userID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return m.jobs.Enqueue(ctx, AnnounceLeaverArgs{FirstName: leaver.FirstName, LastName: leaver.LastName, UniversityID: leaver.UniversityID})
	})
	if err != nil {
		return err
	}

	return nil
}
