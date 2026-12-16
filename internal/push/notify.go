package push

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

const (
	reactionCollapseWindow = time.Minute
	likeCollapseWindow     = time.Hour
	followCollapseWindow   = 24 * time.Hour
)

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
	case EventMatch, EventFollow, EventReferral:
		return &args.ActorID
	case EventPostLike:
		return args.PostID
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
	}
	return nil, 0
}

func (m Module) NotifyJoined(ctx context.Context, userID, conversationID uuid.UUID, groupName string) error {
	return m.runner.Enqueue(ctx, SendArgs{
		Event:          EventGroupJoined,
		RecipientIDs:   []uuid.UUID{userID},
		ActorID:        userID,
		ConversationID: &conversationID,
		GroupName:      &groupName,
	})
}
