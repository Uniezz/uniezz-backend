package meetups

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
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
		switch {
		case row.Joined, row.Refused != nil && !*row.Refused:
			return nil
		case row.closed(m.now()):
			return ErrMeetupClosed
		case row.Refused != nil:
			return ErrRequestRefused
		case row.ParticipantCount >= row.Capacity:
			return ErrMeetupFull
		}
		if row.Official {
			return m.admit(ctx, row, userID)
		}
		if err := m.requestLimiter.Allow(ctx, userID.String()); err != nil {
			if errors.Is(err, ratelimit.ErrLimited) {
				return errors.Join(ErrRateLimited, err)
			}
			return err
		}
		if err := m.requests.insert(ctx, id, userID); err != nil {
			return err
		}
		return m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupRequest, RecipientIDs: []uuid.UUID{row.AuthorID}, ActorID: userID, MeetupID: &id, Preview: row.Goal})
	})
	if err != nil {
		return nil, err
	}
	return m.getMeetup(ctx, userID, id)
}

func (m Module) admit(ctx context.Context, row *meetupRow, userID uuid.UUID) error {
	if _, err := m.participants.insert(ctx, row.ID, userID); err != nil {
		return err
	}
	return m.chat.JoinMeetupChat(ctx, row.ID, row.Goal, userID)
}

func (m Module) acceptRequest(ctx context.Context, authorID, id, userID uuid.UUID) (*Meetup, error) {
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.lockOwn(ctx, authorID, id); err != nil {
			return err
		}
		joined, err := m.participants.exists(ctx, id, userID)
		if err != nil || joined {
			return err
		}
		row, err := m.meetups.get(ctx, authorID, id)
		if err != nil {
			return err
		}
		if row.closed(m.now()) {
			return ErrMeetupClosed
		}
		if err := m.requests.take(ctx, authorID, id, userID); err != nil {
			return err
		}
		if row.ParticipantCount >= row.Capacity {
			return ErrMeetupFull
		}
		if err := m.admit(ctx, row, userID); err != nil {
			return err
		}
		return m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupAccepted, RecipientIDs: []uuid.UUID{userID}, MeetupID: &id, Preview: row.Goal})
	})
	if err != nil {
		return nil, err
	}
	return m.getMeetup(ctx, authorID, id)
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
		if err := m.requests.deletePending(ctx, id, userID); err != nil {
			return err
		}
		deleted, err := m.participants.delete(ctx, id, userID)
		if err != nil || !deleted {
			return err
		}
		if err := m.chat.LeaveMeetupChat(ctx, id, userID); err != nil {
			return err
		}
		row, err := m.meetups.getAny(ctx, id)
		if err != nil {
			return err
		}
		if row.over(m.now()) {
			return nil
		}
		return m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupLeft, RecipientIDs: []uuid.UUID{authorID}, ActorID: userID, MeetupID: &id, Preview: row.Goal})
	})
}

func (m Module) removeParticipant(ctx context.Context, authorID, id, userID uuid.UUID) error {
	if authorID == userID {
		return ErrAuthorCannotLeave
	}
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.lockOwn(ctx, authorID, id); err != nil {
			return err
		}
		deleted, err := m.participants.delete(ctx, id, userID)
		if err != nil || !deleted {
			return err
		}
		if err := m.requests.refuse(ctx, id, userID); err != nil {
			return err
		}
		if err := m.chat.LeaveMeetupChat(ctx, id, userID); err != nil {
			return err
		}
		row, err := m.meetups.getAny(ctx, id)
		if err != nil {
			return err
		}
		if row.over(m.now()) {
			return nil
		}
		return m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupRemoved, RecipientIDs: []uuid.UUID{userID}, MeetupID: &id, Preview: row.Goal})
	})
}
