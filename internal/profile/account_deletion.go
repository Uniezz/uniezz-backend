package profile

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

const recentSignIn = 15 * time.Minute

func (m Module) deleteAccount(ctx context.Context, userID uuid.UUID, signedInAt time.Time) error {
	if m.now().Sub(signedInAt) > recentSignIn {
		return ErrReauthRequired
	}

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
		return m.jobs.Enqueue(ctx, AnnounceLeaverArgs{
			FirstName: leaver.FirstName, LastName: leaver.LastName, Username: leaver.Username, UniversityID: leaver.UniversityID,
		})
	})
	if err != nil {
		return err
	}

	if started {
		m.jobs.Wake()
	}
	return nil
}
