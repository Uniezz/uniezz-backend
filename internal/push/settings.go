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

	categoryCampaigns category = "campaigns"
)

func categoryOf(event Event) category {
	switch event {
	case EventMessage, EventRequest, EventReaction, EventGroupAdded:
		return categoryMessages
	case EventMatch, EventSuperLike, EventLikesWaiting:
		return categoryMatches
	case EventComment, EventReply, EventFollow, EventPostLike, EventCommentLike, EventCourseComment, EventWeeklyDigest, EventPostMilestone,
		EventMeetupNew, EventMeetupsNearby, EventProfessorReview, EventDormReview:
		return categorySocial
	case EventReferral, EventGift, EventCoinGift, EventQuestsWaiting:
		return categoryRewards
	case EventCampaign, EventNudge:
		return categoryCampaigns
	}
	return categoryAny
}

type settingsChange struct {
	Enabled  *bool
	Messages *bool
	Matches  *bool
	Social   *bool
	Rewards  *bool

	Campaigns *bool
	EmailNews *bool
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
	return &NotificationSettings{Enabled: row.Enabled, Messages: row.Messages, Matches: row.Matches, Social: row.Social, Rewards: row.Rewards, Campaigns: row.Campaigns, EmailNews: row.EmailNews}
}
