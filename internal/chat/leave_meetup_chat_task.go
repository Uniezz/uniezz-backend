package chat

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type LeaveMeetupChatArgs struct {
	MeetupID uuid.UUID `json:"meetupId"`
	UserID   uuid.UUID `json:"userId"`
}

func (LeaveMeetupChatArgs) Kind() string { return "chat.leave-meetup-chat.v1" }

func (m Module) leaveMeetupChat(ctx context.Context, args LeaveMeetupChatArgs) error {
	id, err := m.autoGroups.find(ctx, scopeMeetup, args.MeetupID.String())
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	err = m.leaveConversation(ctx, args.UserID, id)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
