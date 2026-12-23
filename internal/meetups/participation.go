package meetups

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

func (m Module) joinMeetup(ctx context.Context, userID, id uuid.UUID) (*Meetup, error) {
	adult, err := m.meetups.isAdult(ctx, userID, adultAge)
	if err != nil {
		return nil, err
	}
	if !adult {
		return nil, ErrAdultsOnly
	}

	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := m.meetups.lock(ctx, id); err != nil {
			return err
		}
		// Read after the lock: a statement that waited on it would count participants from before the wait.
		row, err := m.meetups.get(ctx, userID, id)
		if err != nil {
			return err
		}
		if row.Joined {
			return nil
		}
		if row.CanceledAt != nil || !row.StartsAt.After(m.now()) {
			return ErrMeetupClosed
		}
		if row.ParticipantCount >= row.Capacity {
			return ErrMeetupFull
		}
		if _, err := m.participants.insert(ctx, id, userID); err != nil {
			return err
		}
		return m.chat.JoinMeetupChat(ctx, id, row.Goal, userID)
	})
	if err != nil {
		return nil, err
	}
	return m.getMeetup(ctx, userID, id)
}

func (m Module) leaveMeetup(ctx context.Context, userID, id uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		authorID, err := m.meetups.lock(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if authorID == userID {
			return ErrAuthorCannotLeave
		}
		deleted, err := m.participants.delete(ctx, id, userID)
		if err != nil || !deleted {
			return err
		}
		return m.chat.LeaveMeetupChat(ctx, id, userID)
	})
}
