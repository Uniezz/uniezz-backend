package chat

import (
	"context"

	"github.com/google/uuid"
)

type JoinMeetupChatArgs struct {
	MeetupID uuid.UUID `json:"meetupId"`
	Name     string    `json:"name"`
	UserID   uuid.UUID `json:"userId"`
}

func (JoinMeetupChatArgs) Kind() string { return "chat.join-meetup-chat.v1" }

func (m Module) joinMeetupChat(ctx context.Context, args JoinMeetupChatArgs) error {
	target := autoTarget{Scope: scopeMeetup, Key: args.MeetupID.String(), Name: autoGroupName(args.Name, "")}
	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		group, joinNotes, err := m.joinAutoGroup(ctx, args.UserID, target, true)
		if err != nil || group == nil {
			return err
		}
		notes = append(joinNotes, notification{Event: eventGroupJoined, Recipients: []uuid.UUID{args.UserID}, ConversationID: group.ConversationID, GroupName: group.Name, Scope: group.Scope})
		return nil
	})
	if err != nil {
		return err
	}

	m.publish(ctx, notes)
	return nil
}
