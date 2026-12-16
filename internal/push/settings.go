package push

import (
	"context"

	"github.com/google/uuid"
)

type category string

const (
	categoryAny      category = ""
	categoryMessages category = "messages"
	categoryMatches  category = "matches"
	categorySocial   category = "social"
	categoryRewards  category = "rewards"
)

func categoryOf(event Event) category {
	switch event {
	case EventMessage, EventRequest, EventReaction, EventGroupAdded, EventGroupJoined:
		return categoryMessages
	case EventMatch:
		return categoryMatches
	case EventComment, EventReply, EventFollow, EventPostLike, EventCommentLike, EventCourseComment:
		return categorySocial
	case EventReferral:
		return categoryRewards
	}
	return categoryAny
}

type settingsChange struct {
	Enabled  *bool
	Messages *bool
	Matches  *bool
	Social   *bool
	Rewards  *bool
}

func (c settingsChange) fields() settingsFields {
	return settingsFields(c)
}

func (m Module) getSettings(ctx context.Context, userID uuid.UUID) (*NotificationSettings, error) {
	row, err := m.settings.get(ctx, userID)
	if err != nil {
		return nil, err
	}
	return toSettings(*row), nil
}

func (m Module) updateSettings(ctx context.Context, userID uuid.UUID, c settingsChange) (*NotificationSettings, error) {
	row, err := m.settings.update(ctx, userID, c.fields())
	if err != nil {
		return nil, err
	}
	return toSettings(*row), nil
}

func toSettings(row settingsRow) *NotificationSettings {
	return &NotificationSettings{Enabled: row.Enabled, Messages: row.Messages, Matches: row.Matches, Social: row.Social, Rewards: row.Rewards}
}
