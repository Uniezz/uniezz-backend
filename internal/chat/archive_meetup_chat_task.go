package chat

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type ArchiveMeetupChatArgs struct {
	MeetupID uuid.UUID `json:"meetupId"`
}

func (ArchiveMeetupChatArgs) Kind() string { return "chat.archive-meetup-chat.v1" }

func (m Module) archiveMeetupChat(ctx context.Context, args ArchiveMeetupChatArgs) error {
	id, err := m.autoGroups.find(ctx, scopeMeetup, args.MeetupID.String())
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var removed []uuid.UUID
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := m.conversations.lock(ctx, id); err != nil {
			return err
		}
		var err error
		removed, err = m.members.deleteAll(ctx, id)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	m.publish(ctx, []notification{{Event: eventConversationRemoved, Recipients: removed, ConversationID: id}})
	return nil
}
