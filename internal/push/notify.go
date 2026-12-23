package push

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

const (
	reactionCollapseWindow  = time.Minute
	likeCollapseWindow      = time.Hour
	followCollapseWindow    = 24 * time.Hour
	milestoneCollapseWindow = 24 * time.Hour
	requestCollapseWindow   = 24 * time.Hour
	meetupCollapseWindow    = 24 * time.Hour
	// under a day, so the next day's run is not refused
	reviewCollapseWindow = 20 * time.Hour
	// a student gets at most one push that calls them back a day, whichever comes first
	engagementWindow = 20 * time.Hour
)

// engagementKey keys the one daily push that calls a student back, shared by all such events.
var engagementKey = uuid.MustParse("5b0f3c3e-6f39-4d0e-9a51-2a7c1e0d8f41")

func isEngagement(event Event) bool {
	switch event {
	case EventLikesWaiting, EventQuestsWaiting, EventWeeklyDigest, EventPostMilestone, EventMeetupsNearby:
		return true
	}
	return false
}

func (m Module) Notify(ctx context.Context, args SendArgs) error {
	args.Preview = shortPreview(args.Preview)
	args.RecipientIDs = slices.DeleteFunc(slices.Clone(args.RecipientIDs), func(id uuid.UUID) bool { return id == args.ActorID })
	if len(args.RecipientIDs) == 0 {
		return nil
	}
	if key := groupKey(args); key != nil {
		ids, err := m.notifications.upsert(ctx, args.RecipientIDs, notificationFields{
			Event:     args.Event,
			ActorID:   args.ActorID,
			GroupKey:  *key,
			Others:    args.Others,
			PostID:    args.PostID,
			CommentID: args.CommentID,
			CourseID:  args.CourseID,
			Preview:   args.Preview,
			Mode:      args.Mode,
		})
		if err != nil {
			return err
		}
		args.Notifications = ids
	}
	if key, window := collapseKey(args); key != nil {
		allowed, err := m.deliveries.claim(ctx, args.RecipientIDs, uuid.NewSHA1(*key, []byte(args.Event)), window)
		if err != nil {
			return err
		}
		args.RecipientIDs = allowed
	}
	if isEngagement(args.Event) && len(args.RecipientIDs) > 0 {
		allowed, err := m.deliveries.claim(ctx, args.RecipientIDs, engagementKey, engagementWindow)
		if err != nil {
			return err
		}
		args.RecipientIDs = allowed
	}
	if len(args.RecipientIDs) == 0 {
		return nil
	}
	return m.runner.Enqueue(ctx, args)
}

func (m Module) NotifyRead(ctx context.Context, userID, conversationID uuid.UUID, badge int) error {
	return m.runner.Enqueue(ctx, SendArgs{
		Event:          EventRead,
		RecipientIDs:   []uuid.UUID{userID},
		ActorID:        userID,
		ConversationID: &conversationID,
		Badges:         map[uuid.UUID]int{userID: badge},
	})
}

func groupKey(args SendArgs) *uuid.UUID {
	switch args.Event {
	case EventMatch, EventFollow, EventReferral, EventSuperLike:
		return &args.ActorID
	case EventPostLike:
		return args.PostID
	case EventGift:
		return args.ItemID
	case EventComment, EventReply, EventCommentLike, EventCourseComment:
		return args.CommentID
	}
	return nil
}

func collapseKey(args SendArgs) (*uuid.UUID, time.Duration) {
	switch args.Event {
	case EventReaction:
		return args.MessageID, reactionCollapseWindow
	case EventPostLike:
		return args.PostID, likeCollapseWindow
	case EventCommentLike:
		return args.CommentID, likeCollapseWindow
	case EventFollow:
		return &args.ActorID, followCollapseWindow
	case EventPostMilestone:
		return args.PostID, milestoneCollapseWindow
	case EventMeetupNew:
		return &args.ActorID, meetupCollapseWindow
	case EventProfessorReview:
		return args.ProfessorID, reviewCollapseWindow
	case EventDormReview:
		return args.DormID, reviewCollapseWindow
	case EventMeetupRequest:
		if args.MeetupID == nil {
			return nil, 0
		}
		return new(uuid.NewSHA1(*args.MeetupID, args.ActorID[:])), requestCollapseWindow
	}
	return nil, 0
}
