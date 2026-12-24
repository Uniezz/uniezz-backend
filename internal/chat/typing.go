package chat

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

func (m Module) sendTyping(ctx context.Context, userID, conversationID uuid.UUID) error {
	if !m.hub.allowTyping(userID, conversationID) {
		return nil
	}
	a, err := m.conversations.access(ctx, userID, conversationID)
	if err != nil {
		return err
	}
	if err := a.viewable(); err != nil {
		return err
	}
	if a.Kind == KindDirect && a.Status != StatusApproved && !a.Connected {
		return nil
	}

	recipients, err := m.members.recipients(ctx, conversationID, userID)
	if err != nil {
		return err
	}
	recipients = slices.DeleteFunc(recipients, func(id uuid.UUID) bool { return id == userID })
	students, err := m.studentMap(ctx, []uuid.UUID{userID})
	if err != nil {
		return err
	}
	m.hub.publishEphemeral(recipients, encodeEvent(eventTyping, typingEvent{ConversationID: conversationID, UserID: userID, Student: studentOf(students, &userID)}))
	return nil
}
