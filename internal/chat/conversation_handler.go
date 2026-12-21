package chat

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

type conversationHandler struct {
	chat Module
}

type Kind string

const (
	KindDirect Kind = "direct"
	KindGroup  Kind = "group"
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleMember Role = "member"
)

type Origin string

const (
	OriginMatch   Origin = "match"
	OriginRequest Origin = "request"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusDeclined Status = "declined"
)

type Student struct {
	ID           *uuid.UUID           `json:"id" format:"uuid" nullable:"true" doc:"Null when the student deleted their account"`
	Deleted      bool                 `json:"deleted" doc:"true when the student deleted their account"`
	FirstName    *string              `json:"firstName" nullable:"true" example:"Jan"`
	LastName     *string              `json:"lastName" nullable:"true" example:"Kowalski"`
	Username     *string              `json:"username" nullable:"true" doc:"Shown when the student has no first or last name"`
	UniversityID *string              `json:"universityId" nullable:"true" example:"umcs"`
	AvatarURL    *string              `json:"avatarUrl" nullable:"true"`
	Roles        []auth.Role          `json:"roles" doc:"Staff roles of the student; empty for students without one and for deleted students. Set by Uniezz, never by the student"`
	RoleName     *string              `json:"roleName" nullable:"true" doc:"Name of the student's staff role as set in the admin panel; null for students without one and for deleted students" example:"FAQ editor"`
	Style        rewards.StudentStyle `json:"style" doc:"What the student wears from the shop; show it wherever the name or avatar is shown"`
}

type Presence struct {
	Online     bool       `json:"online" doc:"true while the student has the app open"`
	LastSeenAt *time.Time `json:"lastSeenAt" nullable:"true" doc:"When the student was last online; null while online, when never seen, or when the student hides it (show \"last seen recently\")"`
}

type Conversation struct {
	ID              uuid.UUID  `json:"id" format:"uuid"`
	Kind            Kind       `json:"kind" enum:"direct,group"`
	Name            *string    `json:"name" nullable:"true" doc:"Null for direct conversations"`
	Description     *string    `json:"description" nullable:"true" example:"Notatki i terminy z pierwszego roku" doc:"The group's description, set by its owner. Null for direct conversations and for groups without one"`
	AvatarURL       *string    `json:"avatarUrl" nullable:"true" doc:"The group's photo. Null for direct conversations, for groups without a photo and when a moderator removed it; a direct conversation shows peer.avatarUrl"`
	ColorHue        *int       `json:"colorHue" nullable:"true" minimum:"0" maximum:"359" doc:"Hue of the viewer's own message bubbles in degrees, the same for every member; the app picks the lightness. Null for the default colour"`
	LastSeq         int64      `json:"lastSeq" doc:"Position of the newest message"`
	ChangeSeq       int64      `json:"changeSeq" doc:"Sync cursor: pass the highest value you hold as changedAfter to list what changed since"`
	LastReadSeq     int64      `json:"lastReadSeq"`
	PeerLastReadSeq *int64     `json:"peerLastReadSeq" nullable:"true" doc:"Newest position the other student of a direct conversation has read; read.updated events keep it current. Null for groups and when the other student deleted their account"`
	UnreadCount     int        `json:"unreadCount"`
	Pinned          bool       `json:"pinned" doc:"The caller pinned the conversation; pinned conversations come first in the caller's list"`
	Muted           bool       `json:"muted" doc:"The caller muted the conversation: its messages send the caller no push, but still count as unread"`
	MutedUntil      *time.Time `json:"mutedUntil" nullable:"true" doc:"When the caller's mute ends; null when not muted or muted until unmuted"`
	ClearedSeq      int64      `json:"clearedSeq" doc:"The viewer deleted the messages up to this position for themselves; drop them from the cache. 0 when never"`
	LastMessage     *Message   `json:"lastMessage,omitempty" doc:"Newest message the viewer may see; omitted when there is none"`
	Peer            *Student   `json:"peer,omitempty" doc:"The other student of a direct conversation; omitted for groups"`
	Presence        *Presence  `json:"presence,omitempty" doc:"Whether the other student of a direct conversation is online; omitted for groups. presence.updated events on the stream keep it current"`
	MemberCount     *int       `json:"memberCount" nullable:"true" doc:"Null for direct conversations"`
	MyRole          *Role      `json:"myRole" nullable:"true" enum:"owner,member" doc:"Null for direct conversations"`
	Origin          *Origin    `json:"origin" nullable:"true" enum:"match,request" doc:"How the direct conversation began; request stays even after the students match. Null for groups"`
	Status          *Status    `json:"status" nullable:"true" enum:"pending,approved" doc:"pending until the recipient accepts or replies; a declined request still shows pending to its sender. Null for groups"`
	Incoming        *bool      `json:"incoming" nullable:"true" doc:"true when the other student started the direct conversation. Null for groups"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type openDirectConversationInput struct {
	Body struct {
		UserID uuid.UUID `json:"userId" format:"uuid" doc:"Any student; without a Connection the conversation starts as a message request"`
	}
}

type openDirectConversationOutput struct {
	Status int
	Body   Conversation
}

var openDirectConversationOperation = auth.Authenticated(huma.Operation{
	OperationID:   "openDirectConversation",
	Method:        http.MethodPost,
	Path:          "/chat/conversations/direct",
	Summary:       "Open the direct conversation with a student",
	Description:   "Returns 201 when the conversation was created and 200 when it already existed. A student who is not a Connection and has no conversation with the caller answers 409 request_required: send the first message with POST /chat/requests. Students who do not accept messages from the caller, blocked either way, banned or unknown answer 404.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
})

func (h *conversationHandler) openDirectConversation(ctx context.Context, in *openDirectConversationInput) (*openDirectConversationOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, created, err := h.chat.openDirect(ctx, viewerID, in.Body.UserID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &openDirectConversationOutput{Status: http.StatusOK, Body: *conversation}
	if created {
		out.Status = http.StatusCreated
	}
	return out, nil
}

type groupRequest struct {
	Name      string      `json:"name" maxLength:"400" doc:"1–80 characters after HTML is stripped" example:"Informatyka rok 2"`
	MemberIDs []uuid.UUID `json:"memberIds" minItems:"1" maxItems:"49" uniqueItems:"true" doc:"Students to add, each one of your Connections or students you and they follow whose whoCanMessage lets you message them, not blocked"`
}

type createGroupConversationInput struct {
	IdempotencyKey string `header:"Idempotency-Key" minLength:"36" maxLength:"36" doc:"A UUID. Repeating the request with the same key returns the group the first one created instead of creating another"`
	Body           groupRequest
}

type createGroupConversationOutput struct {
	Replayed string `header:"Idempotent-Replayed" doc:"true when the group was created by an earlier request with the same key"`
	Body     Conversation
}

var createGroupConversationOperation = auth.Authenticated(huma.Operation{
	OperationID:   "createGroupConversation",
	Method:        http.MethodPost,
	Path:          "/chat/conversations/groups",
	Summary:       "Create a group conversation",
	Description:   "The caller becomes the owner. At most 5 groups per hour and 50 members including the owner.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
})

func (h *conversationHandler) createGroupConversation(ctx context.Context, in *createGroupConversationInput) (*createGroupConversationOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, replayed, err := h.chat.createGroup(ctx, userID, groupChange{
		Name:      in.Body.Name,
		MemberIDs: in.Body.MemberIDs,
		Key:       in.IdempotencyKey,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &createGroupConversationOutput{Body: *conversation}
	if replayed {
		out.Replayed = "true"
	}
	return out, nil
}

type listChatConversationsInput struct {
	httpapi.PageQuery
	Q    string `query:"q" maxLength:"200" example:"Jan" doc:"Up to 5 words of at least 3 characters; every word must appear in the group's name or the other student's name or username, case and accents ignored; blank means no search"`
	Kind Kind   `query:"kind" enum:"direct,group" doc:"Only conversations of this kind; omitted for every kind"`
}

type listChatConversationsOutput struct {
	Body struct {
		Items      []Conversation `json:"items"`
		NextCursor *string        `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

var listChatConversationsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listChatConversations",
	Method:      http.MethodGet,
	Path:        "/chat/conversations",
	Summary:     "List the logged-in student's conversations",
	Description: "Newest activity first, paginated by cursor, and only direct conversations or only groups when kind is set. Message requests the caller has not accepted yet, and direct conversations with a block either way, are left out.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *conversationHandler) listConversations(ctx context.Context, in *listChatConversationsInput) (*listChatConversationsOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.chat.listConversations(ctx, conversationQuery{ViewerID: viewerID, Search: in.Q, Kind: in.Kind, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listChatConversationsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type getChatConversationInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type getChatConversationOutput struct {
	Body Conversation
}

var getChatConversationOperation = auth.Authenticated(huma.Operation{
	OperationID: "getChatConversation",
	Method:      http.MethodGet,
	Path:        "/chat/conversations/{id}",
	Summary:     "Get one of the logged-in student's conversations",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusNotFound},
})

func (h *conversationHandler) getConversation(ctx context.Context, in *getChatConversationInput) (*getChatConversationOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, err := h.chat.getConversation(ctx, viewerID, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getChatConversationOutput{Body: *conversation}, nil
}

type updateChatConversationInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Name          *string    `json:"name,omitempty" maxLength:"400" doc:"1–80 characters after HTML is stripped" example:"Informatyka rok 2"`
		Description   *string    `json:"description,omitempty" maxLength:"2000" doc:"At most 500 characters after HTML is stripped; an empty string removes the description" example:"Notatki i terminy z pierwszego roku"`
		AvatarMediaID *uuid.UUID `json:"avatarMediaId,omitempty" format:"uuid" doc:"mediaId of a group_avatar image uploaded through createMediaUpload; the previous photo is deleted"`
	}
}

type updateChatConversationOutput struct {
	Body Conversation
}

var updateChatConversationOperation = auth.Authenticated(huma.Operation{
	OperationID: "updateChatConversation",
	Method:      http.MethodPatch,
	Path:        "/chat/conversations/{id}",
	Summary:     "Change a group conversation's name, description or photo",
	Description: "Only the owner may change a group; each changed field sends the members a system message. Fields left out stay as they are, and sending the current value again changes nothing.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound},
})

func (h *conversationHandler) updateConversation(ctx context.Context, in *updateChatConversationInput) (*updateChatConversationOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, err := h.chat.updateGroup(ctx, userID, groupProfileChange{
		ConversationID: in.ID,
		Name:           in.Body.Name,
		Description:    in.Body.Description,
		AvatarMediaID:  in.Body.AvatarMediaID,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &updateChatConversationOutput{Body: *conversation}, nil
}

type deleteChatConversationAvatarInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteChatConversationAvatarOperation = auth.Authenticated(huma.Operation{
	OperationID:   "deleteChatConversationAvatar",
	Method:        http.MethodDelete,
	Path:          "/chat/conversations/{id}/avatar",
	Summary:       "Remove a group conversation's photo",
	Description:   "Only the owner may remove it; the members get a system message. Succeeds when the group has no photo.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound},
})

func (h *conversationHandler) deleteConversationAvatar(ctx context.Context, in *deleteChatConversationAvatarInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.chat.removeGroupAvatar(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type updateMyChatConversationInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Pinned     *bool      `json:"pinned,omitempty" doc:"true pins the conversation at the top of the caller's list, at most 3 at a time; false unpins it"`
		Muted      *bool      `json:"muted,omitempty" doc:"true stops pushes for its messages, false turns them back on"`
		MutedUntil *time.Time `json:"mutedUntil,omitempty" doc:"With muted true, the time pushes come back by themselves; must be in the future. Left out, the mute lasts until unmuted"`
	}
}

type updateMyChatConversationOutput struct {
	Body Conversation
}

var updateMyChatConversationOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID: "updateMyChatConversation",
	Method:      http.MethodPatch,
	Path:        "/chat/conversations/{id}/me",
	Summary:     "Pin or mute a direct or group conversation for the caller",
	Description: "Changes only the caller's own view: other members see nothing. Pinning a 4th conversation answers 409 pin_limit_reached; sending the current value again changes nothing.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
}))

func (h *conversationHandler) updateMyConversation(ctx context.Context, in *updateMyChatConversationInput) (*updateMyChatConversationOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, err := h.chat.updateMyConversation(ctx, userID, myConversationChange{
		ConversationID: in.ID,
		Pinned:         in.Body.Pinned,
		Muted:          in.Body.Muted,
		MutedUntil:     in.Body.MutedUntil,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &updateMyChatConversationOutput{Body: *conversation}, nil
}

type deleteChatConversationInput struct {
	ID          uuid.UUID `path:"id" format:"uuid"`
	ForEveryone bool      `query:"forEveryone" doc:"Delete a direct conversation with all its messages, images and files for both students instead of only for the caller"`
}

var deleteChatConversationOperation = auth.Authenticated(huma.Operation{
	OperationID:   "deleteChatConversation",
	Method:        http.MethodDelete,
	Path:          "/chat/conversations/{id}",
	Summary:       "Delete a direct or group conversation for the caller, or a direct conversation for both students",
	Description:   "For the caller only, the messages so far disappear and the conversation leaves the list until a new message arrives; group membership stays. forEveryone deletes a direct conversation for both students, and opening it again starts a new one; groups answer 400. A conversation that is already gone succeeds.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
})

func (h *conversationHandler) deleteConversation(ctx context.Context, in *deleteChatConversationInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.chat.deleteConversationFor(ctx, userID, deleteConversationChange{ConversationID: in.ID, ForEveryone: in.ForEveryone}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
