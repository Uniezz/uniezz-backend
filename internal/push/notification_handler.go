package push

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type notificationHandler struct {
	push Module
}

func (Event) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{EventMatch, EventComment, EventReply, EventFollow, EventPostLike, EventCommentLike, EventCourseComment, EventReferral, EventGift, EventSuperLike, EventCampaign}
	return schema
}

type Actor struct {
	ID        uuid.UUID            `json:"id" format:"uuid"`
	FirstName *string              `json:"firstName" nullable:"true" example:"Anna" doc:"Null when the student has not set it"`
	LastName  *string              `json:"lastName" nullable:"true" example:"Kowalska" doc:"Null when the student has not set it"`
	Username  *string              `json:"username" nullable:"true" doc:"Shown when the student has no first or last name"`
	AvatarURL *string              `json:"avatarUrl" nullable:"true" doc:"Null when the student has no avatar"`
	Style     rewards.StudentStyle `json:"style" doc:"What the student wears from the shop; show it wherever the name or avatar is shown"`
}

type NotificationCampaign struct {
	ID       uuid.UUID `json:"id" format:"uuid"`
	Title    string    `json:"title"`
	Text     string    `json:"text"`
	Link     *string   `json:"link" nullable:"true" doc:"https address to open; null when the campaign has none"`
	ImageURL *string   `json:"imageUrl" nullable:"true" doc:"Null when the campaign has no picture"`
}

type Notification struct {
	ID        uuid.UUID             `json:"id" format:"uuid"`
	Event     Event                 `json:"event" doc:"More events may be added; skip an unknown one"`
	Actor     Actor                 `json:"actor" doc:"Who did it; for likes, the latest student. For campaign, the reader themselves: show uniezz instead"`
	Others    int                   `json:"others" doc:"How many other students liked it as well; 0 for other events"`
	PostID    *uuid.UUID            `json:"postId" format:"uuid" nullable:"true" doc:"The post of comment, reply, post_like and comment_like; null otherwise"`
	CommentID *uuid.UUID            `json:"commentId" format:"uuid" nullable:"true" doc:"The new comment of comment, reply and course_comment, or the liked comment of comment_like; null otherwise"`
	CourseID  *uuid.UUID            `json:"courseId" format:"uuid" nullable:"true" doc:"The course of course_comment; null otherwise"`
	Preview   *string               `json:"preview" nullable:"true" doc:"The first 150 characters of the comment; null for events without text. For gift, the badge's emoji; null when it is not a badge"`
	Mode      *string               `json:"mode" nullable:"true" enum:"friends,studyBuddy,dating" doc:"The mode of super_like, to open the deck in; null otherwise"`
	Campaign  *NotificationCampaign `json:"campaign,omitempty" doc:"What to show for campaign, in the reader's language; omitted otherwise"`
	UpdatedAt time.Time             `json:"updatedAt" doc:"When it last happened"`
}

type listMyPushNotificationsInput struct {
	httpapi.PageQuery
}

type listMyPushNotificationsOutput struct {
	Body struct {
		Items      []Notification `json:"items"`
		NextCursor *string        `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get older notifications; null on the last page"`
	}
}

var listMyPushNotificationsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listMyPushNotifications",
	Method:      http.MethodGet,
	Path:        "/push/notifications/me",
	Summary:     "List the logged-in student's notifications: matches, comments, replies, likes, followers and invites",
	Description: "Newest first. Likes of one post or comment and repeated follows by one student share a single entry that moves to the top. Entries are kept until removed or for 30 days; chat messages are not listed here.",
	Tags:        []string{"push"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *notificationHandler) listNotifications(ctx context.Context, in *listMyPushNotificationsInput) (*listMyPushNotificationsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.push.listNotifications(ctx, notificationQuery{UserID: userID, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listMyPushNotificationsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type deleteMyPushNotificationInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteMyPushNotificationOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "deleteMyPushNotification",
	Method:        http.MethodDelete,
	Path:          "/push/notifications/{id}",
	Summary:       "Remove one of the logged-in student's notifications",
	Description:   "Call it when the student opens the notification, from the list or from the push (data.notificationId). Removing one that is already gone succeeds.",
	Tags:          []string{"push"},
	DefaultStatus: http.StatusNoContent,
}))

func (h *notificationHandler) deleteNotification(ctx context.Context, in *deleteMyPushNotificationInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.push.removeNotification(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var deleteMyPushNotificationsOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "deleteMyPushNotifications",
	Method:        http.MethodDelete,
	Path:          "/push/notifications/me",
	Summary:       "Remove all of the logged-in student's notifications",
	Description:   "Call it when the student has seen the whole list.",
	Tags:          []string{"push"},
	DefaultStatus: http.StatusNoContent,
}))

func (h *notificationHandler) deleteNotifications(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.push.removeNotifications(ctx, userID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
