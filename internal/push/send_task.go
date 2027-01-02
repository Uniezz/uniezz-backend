package push

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
)

// quietChannel is the Android channel without sound that the app creates for follow-up chat messages.
const quietChannel = "quiet"

type Event string

const (
	EventMessage       Event = "message"
	EventRequest       Event = "request"
	EventMatch         Event = "match"
	EventReaction      Event = "reaction"
	EventGroupAdded    Event = "group_added"
	EventComment       Event = "comment"
	EventReply         Event = "reply"
	EventFollow        Event = "follow"
	EventPostLike      Event = "post_like"
	EventCommentLike   Event = "comment_like"
	EventCourseComment Event = "course_comment"
	EventReferral      Event = "referral"
	EventGift          Event = "gift"
	EventCoinGift      Event = "coin_gift"
	EventSuperLike     Event = "super_like"
	EventCampaign      Event = "campaign"
	EventNudge         Event = "nudge"
	EventRead          Event = "read"
	EventModeration    Event = "moderation"

	// The pushes that call a student back: at most one of them a day each, and never in the notification list.
	EventLikesWaiting  Event = "likes_waiting"
	EventQuestsWaiting Event = "quests_waiting"
	EventWeeklyDigest  Event = "weekly_digest"
	EventPostMilestone Event = "post_milestone"
	EventMeetupsNearby Event = "meetups_nearby"

	EventMeetupRequest         Event = "meetup_request"
	EventMeetupRequestsWaiting Event = "meetup_requests_waiting"
	EventMeetupAccepted        Event = "meetup_accepted"
	EventMeetupLeft            Event = "meetup_left"
	EventMeetupRemoved         Event = "meetup_removed"
	EventMeetupCanceled        Event = "meetup_canceled"
	EventMeetupNew             Event = "meetup_new"

	EventProfessorReview Event = "professor_review"
	EventDormReview      Event = "dorm_review"

	EventVerificationApproved Event = "verification_approved"
	EventVerificationDeclined Event = "verification_declined"
)

type SendArgs struct {
	Event          Event                   `json:"event"`
	RecipientIDs   []uuid.UUID             `json:"recipientIds"`
	ActorID        uuid.UUID               `json:"actorId"`
	ConversationID *uuid.UUID              `json:"conversationId,omitempty"`
	MessageID      *uuid.UUID              `json:"messageId,omitempty"`
	PostID         *uuid.UUID              `json:"postId,omitempty"`
	CommentID      *uuid.UUID              `json:"commentId,omitempty"`
	CourseID       *uuid.UUID              `json:"courseId,omitempty"`
	MeetupID       *uuid.UUID              `json:"meetupId,omitempty"`
	ProfessorID    *uuid.UUID              `json:"professorId,omitempty"`
	DormID         *uuid.UUID              `json:"dormId,omitempty"`
	ItemID         *uuid.UUID              `json:"itemId,omitempty"`
	Mode           string                  `json:"mode,omitempty"`
	Campaign       *Campaign               `json:"campaign,omitempty"`
	GroupName      *string                 `json:"groupName,omitempty"`
	Preview        string                  `json:"preview,omitempty"`
	Emoji          string                  `json:"emoji,omitempty"`
	Others         int                     `json:"others,omitempty"`
	Count          int                     `json:"count,omitempty"`
	Coins          int                     `json:"coins,omitempty"`
	Badges         map[uuid.UUID]int       `json:"badges,omitempty"`
	Quiet          []uuid.UUID             `json:"quiet,omitempty"`
	Notifications  map[uuid.UUID]uuid.UUID `json:"notifications,omitempty"`
}

func (SendArgs) Kind() string { return "push.send.v1" }

func (m Module) send(ctx context.Context, args SendArgs) error {
	targets, err := m.tokens.listTargets(ctx, args.RecipientIDs, categoryOf(args.Event))
	if err != nil || len(targets) == 0 {
		return err
	}
	var name *string
	if args.Event != EventRead && args.ActorID != uuid.Nil {
		if name, err = m.students.displayName(ctx, args.ActorID); err != nil {
			return err
		}
	}

	messages := make([]expoMessage, 0, len(targets))
	for _, t := range targets {
		messages = append(messages, message(args, name, t))
	}
	invalid, sendErr := m.expo.send(ctx, messages)
	if len(invalid) > 0 {
		if err := m.tokens.deleteMany(ctx, invalid); err != nil {
			return err
		}
	}
	return sendErr
}

func message(args SendArgs, name *string, t targetRow) expoMessage {
	data := map[string]string{"event": string(args.Event)}
	for key, id := range map[string]*uuid.UUID{
		"conversationId": args.ConversationID,
		"messageId":      args.MessageID,
		"postId":         args.PostID,
		"commentId":      args.CommentID,
		"courseId":       args.CourseID,
		"meetupId":       args.MeetupID,
		"professorId":    args.ProfessorID,
		"dormId":         args.DormID,
	} {
		if id != nil {
			data[key] = id.String()
		}
	}
	if id, ok := args.Notifications[t.UserID]; ok {
		data["notificationId"] = id.String()
	}
	if args.Mode != "" {
		data["mode"] = args.Mode
	}
	threadID := ""
	if args.ConversationID != nil {
		threadID = args.ConversationID.String()
	}
	var badge *int
	if n, ok := args.Badges[t.UserID]; ok {
		badge = &n
	}
	if args.Event == EventRead {
		return expoMessage{To: t.Token, Data: data, ContentAvailable: true, Badge: badge}
	}

	actor := fallbackTitle
	if name != nil && *name != "" {
		actor = *name
	}
	title, body := actor, ""
	switch args.Event {
	case EventMessage:
		body = orPhoto(args.Preview)
	case EventRequest:
		title, body = fmt.Sprintf(phrase(args.Event, t.Language), actor), args.Preview
	case EventReaction:
		body = fmt.Sprintf(phrase(args.Event, t.Language), args.Emoji, orPhoto(args.Preview))
	case EventGroupAdded:
		body = fmt.Sprintf(phrase(args.Event, t.Language), actor)
	case EventModeration, EventVerificationApproved, EventVerificationDeclined, EventNudge:
		title, body = fallbackTitle, phrase(args.Event, t.Language)
	case EventCampaign:
		return campaignMessage(*args.Campaign, t, data)
	case EventCoinGift:
		title, body = fallbackTitle, fmt.Sprintf(phrase(args.Event, t.Language), args.Coins)
	case EventLikesWaiting, EventMeetupsNearby:
		title, body = fallbackTitle, fmt.Sprintf(wordingOfDay(args.Event, t.Language, time.Now()), args.Count)
	case EventPostMilestone:
		title, body = fallbackTitle, fmt.Sprintf(phrase(args.Event, t.Language), args.Count)
	case EventQuestsWaiting:
		title, body = fallbackTitle, wordingOfDay(args.Event, t.Language, time.Now())
	case EventMeetupAccepted, EventMeetupRemoved, EventMeetupCanceled, EventProfessorReview, EventDormReview:
		title, body = args.Preview, phrase(args.Event, t.Language)
	case EventMeetupRequestsWaiting:
		title, body = args.Preview, fmt.Sprintf(phrase(args.Event, t.Language), args.Count)
	case EventWeeklyDigest:
		title, body = fallbackTitle, fmt.Sprintf(phrase(args.Event, t.Language), args.Count, args.Coins)
	default:
		data["userId"] = args.ActorID.String()
		if args.Others > 0 {
			title = fmt.Sprintf(phrase(eventOthers, t.Language), actor, args.Others)
		}
		body = phrase(args.Event, t.Language)
		if args.Preview != "" {
			body += ": " + args.Preview
		}
	}
	switch {
	case args.GroupName != nil && args.Event == EventGroupAdded:
		title = *args.GroupName
	case args.GroupName != nil:
		body = title + ": " + body
		title = *args.GroupName
	}
	msg := expoMessage{To: t.Token, Title: title, Body: body, Data: data, Sound: "default", ChannelID: "default", ThreadID: threadID, Badge: badge}
	if slices.Contains(args.Quiet, t.UserID) {
		msg.Sound, msg.ChannelID = "", quietChannel
	}
	return msg
}

func orPhoto(preview string) string {
	if preview == "" {
		return photoPreview
	}
	return preview
}
