package chat

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

func (m Module) JoinMeetupChat(ctx context.Context, meetupID uuid.UUID, name string, userID uuid.UUID) error {
	return m.jobs.Enqueue(ctx, JoinMeetupChatArgs{MeetupID: meetupID, Name: name, UserID: userID})
}

func (m Module) LeaveMeetupChat(ctx context.Context, meetupID, userID uuid.UUID) error {
	return m.jobs.Enqueue(ctx, LeaveMeetupChatArgs{MeetupID: meetupID, UserID: userID})
}

func (m Module) ArchiveMeetupChat(ctx context.Context, meetupID uuid.UUID) error {
	return m.jobs.Enqueue(ctx, ArchiveMeetupChatArgs{MeetupID: meetupID})
}

func (m Module) MeetupChat(ctx context.Context, meetupID uuid.UUID) (*uuid.UUID, error) {
	id, err := m.autoGroups.find(ctx, scopeMeetup, meetupID.String())
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}
