package chat

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/study"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type messageHandler struct {
	chat Module
}

type MessageKind string

const (
	MessageText     MessageKind = "text"
	MessageSystem   MessageKind = "system"
	MessagePoll     MessageKind = "poll"
	MessageEvent    MessageKind = "event"
	MessageLocation MessageKind = "location"
	MessagePost     MessageKind = "post"
)

func (MessageKind) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{MessageText, MessageSystem, MessagePoll, MessageEvent, MessageLocation, MessagePost}
	return schema
}

type Attachment struct {
	MediaID     uuid.UUID `json:"mediaId" format:"uuid"`
	ContentType string    `json:"contentType" example:"application/pdf" doc:"MIME type the file was uploaded with; image/* types are images, anything else is a file"`
	Size        int64     `json:"size" example:"482113" doc:"File size in bytes"`
	FileName    *string   `json:"fileName" nullable:"true" example:"Lecture 3.pdf" doc:"Name the sender gave the file; null for images"`
	URL         string    `json:"url" doc:"Presigned download URL, valid until expiresAt; fetch the message again for a fresh one. Files download as attachments under fileName, images open inline"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type LinkPreview struct {
	URL         string  `json:"url" example:"https://www.umcs.pl/en/" doc:"The previewed link as found in the body"`
	Title       *string `json:"title" nullable:"true" example:"Maria Curie-Skłodowska University" doc:"Null when the page has none"`
	Description *string `json:"description" nullable:"true" doc:"Null when the page has none"`
	SiteName    *string `json:"siteName" nullable:"true" example:"UMCS" doc:"Null when the page has none"`
	ImageURL    *string `json:"imageUrl" nullable:"true" doc:"A copy stored by Uniezz, presigned like attachments; null when the page has no usable image"`
}

func (CardType) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{CardPost, CardCourse, CardNotes, CardProfile}
	return schema
}

type SharedCard struct {
	ItemType  CardType       `json:"itemType" doc:"More types may be added; show an unknown one as the message body"`
	ItemID    uuid.UUID      `json:"itemId" format:"uuid"`
	Available bool           `json:"available" doc:"False when the item was deleted or the viewer may not see it, and in stream events; fetch the message to resolve it"`
	Title     *string        `json:"title" nullable:"true" doc:"Null when the card is not available"`
	Subtitle  *string        `json:"subtitle" nullable:"true" doc:"The post author, the faculty of the course, the course of the notes or the primary programme of the student; null when not available or unknown"`
	ImageURL  *string        `json:"imageUrl" nullable:"true" doc:"First image of a post, the image of notes that are a photo, or the avatar of a student; null otherwise"`
	Post      *SharedPost    `json:"post,omitempty" doc:"Set only when itemType is post and the card is available"`
	Course    *SharedCourse  `json:"course,omitempty" doc:"Set only when itemType is course and the card is available"`
	Notes     *SharedNotes   `json:"notes,omitempty" doc:"Set only when itemType is notes and the card is available"`
	Profile   *SharedProfile `json:"profile,omitempty" doc:"Set only when itemType is profile and the card is available"`
}

type SharedPost struct {
	Author        feed.Author `json:"author"`
	CreatedAt     time.Time   `json:"createdAt"`
	Type          string      `json:"type" enum:"announcement,event,question"`
	LikesCount    int         `json:"likesCount" example:"12"`
	CommentsCount int         `json:"commentsCount" example:"3"`
}

type SharedCourse struct {
	UniversityID  string  `json:"universityId" example:"umcs"`
	Faculty       string  `json:"faculty" doc:"Name of the faculty" example:"Wydział Matematyki, Fizyki i Informatyki"`
	Difficulty    int     `json:"difficulty" minimum:"1" maximum:"5" example:"4"`
	RatingAverage float64 `json:"ratingAverage" doc:"Average student rating from 1 to 5, 0 when nobody rated yet" example:"4.2"`
	RatingCount   int     `json:"ratingCount" example:"17"`
}

type SharedNotes struct {
	Type         study.FileType `json:"type" enum:"exam,colloquium,lab,notes"`
	CourseName   string         `json:"courseName" example:"Calculus I"`
	UniversityID string         `json:"universityId" example:"umcs"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type SharedProfile struct {
	AvatarURL    *string              `json:"avatarUrl" nullable:"true" doc:"Null when the student has no avatar"`
	UniversityID string               `json:"universityId" example:"umcs"`
	Programme    *string              `json:"programme" nullable:"true" doc:"The student's primary programme; null when they have none" example:"Computer Science"`
	Style        rewards.StudentStyle `json:"style" doc:"What the student wears from the shop; show it wherever the name or avatar is shown"`
}

type cardRequest struct {
	ItemType CardType  `json:"itemType" enum:"post,course,notes,profile"`
	ItemID   uuid.UUID `json:"itemId" format:"uuid"`
}

func (r *cardRequest) change() *cardChange {
	if r == nil {
		return nil
	}
	return &cardChange{ItemType: r.ItemType, ItemID: r.ItemID}
}

type ReplyPreview struct {
	ID        uuid.UUID    `json:"id" format:"uuid" doc:"The answered message"`
	Available bool         `json:"available" doc:"False when the answered message was deleted or is hidden from the viewer, and in stream events; then render it from the client's cache or getChatMessage"`
	Sender    *Student     `json:"sender,omitempty" doc:"Omitted when the answered message is not available"`
	Kind      *MessageKind `json:"kind" nullable:"true" doc:"Null when the answered message is not available"`
	Body      *string      `json:"body" nullable:"true" doc:"The first 100 characters; null for attachments only and when the answered message is not available"`
}

type Forward struct {
	Available bool     `json:"available" doc:"False in stream events; fetch the message to learn the original author"`
	Sender    *Student `json:"sender,omitempty" doc:"Who wrote the original message; omitted when not available, when the author deleted their account, or when the author and the viewer have blocked each other"`
}

type Message struct {
	ID             uuid.UUID       `json:"id" format:"uuid"`
	ConversationID uuid.UUID       `json:"conversationId" format:"uuid"`
	Seq            int64           `json:"seq" doc:"Position in the conversation; display order"`
	ChangeSeq      int64           `json:"changeSeq" doc:"Sync cursor value of the message's latest change"`
	Kind           MessageKind     `json:"kind" doc:"More kinds may be added; show an unknown kind as its body text"`
	Sender         Student         `json:"sender"`
	Body           *string         `json:"body" nullable:"true" doc:"Null for system messages, messages of attachments only and deleted messages"`
	Payload        map[string]any  `json:"payload" doc:"System messages: {event, actorId, params}; empty for others. Clients translate the event code: group_created, renamed, member_added, member_removed, member_left, member_joined, owner_changed, avatar_changed, avatar_removed, description_changed, description_removed, color_changed, color_removed, or connected when the two students of a direct conversation became a Connection"`
	ClientID       *uuid.UUID      `json:"clientId" format:"uuid" nullable:"true" doc:"The Idempotency-Key the sender used; null for system messages"`
	Attachments    []Attachment    `json:"attachments"`
	Poll           *Poll           `json:"poll,omitempty" doc:"Set when kind is poll and the message is not deleted"`
	Event          *Event          `json:"event,omitempty" doc:"Set when kind is event and the message is not deleted"`
	Location       *Location       `json:"location,omitempty" doc:"Set when kind is location and the message is not deleted"`
	Card           *SharedCard     `json:"card,omitempty" doc:"Set when kind is post and the message is not deleted: a live link to a post, course, notes or student profile"`
	ReplyTo        *ReplyPreview   `json:"replyTo,omitempty" doc:"Set when the message answers another message of the conversation"`
	Forward        *Forward        `json:"forward,omitempty" doc:"Set when the message was forwarded from another conversation"`
	Reactions      []ReactionCount `json:"reactions" doc:"Emojis students reacted with, most used first; empty for deleted messages"`
	LinkPreview    *LinkPreview    `json:"linkPreview,omitempty" doc:"Preview of the first https link in the body. Omitted while it is being fetched (a message.updated event follows), when fetching failed, and when the message has no link"`
	CreatedAt      time.Time       `json:"createdAt"`
	EditedAt       *time.Time      `json:"editedAt" nullable:"true" doc:"When the sender last changed the text; null when it was never edited"`
	DeletedAt      *time.Time      `json:"deletedAt" nullable:"true" doc:"Set when the sender or a moderator deleted the message; body, payload and attachments are then empty"`
}

type listChatMessagesInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
	httpapi.PageQuery
	ChangedAfter string `query:"changedAfter" pattern:"^[0-9]{1,18}$" maxLength:"18" doc:"Catch-up mode: list messages created or changed after this changeSeq, oldest change first. Pass nextCursor as cursor to continue. Without it, messages are listed newest first by seq"`
	AroundID     string `query:"aroundId" format:"uuid" doc:"Jump mode: a page around this message (it and older ones, then newer ones), newest first. Not allowed with cursor or changedAfter. Pass nextCursor for older pages and newerCursor for newer pages"`
}

type listChatMessagesOutput struct {
	Body struct {
		Items       []Message `json:"items"`
		NextCursor  *string   `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get older messages (or the next catch-up page); null when there are none"`
		NewerCursor *string   `json:"newerCursor" nullable:"true" doc:"Pass as cursor to get newer messages after a jump (aroundId); null when there are none or outside jump mode. Every page is still newest first"`
	}
}

var listChatMessagesOperation = auth.Authenticated(huma.Operation{
	OperationID: "listChatMessages",
	Method:      http.MethodGet,
	Path:        "/chat/conversations/{id}/messages",
	Summary:     "List messages of a conversation, or the ones that changed",
	Description: "History mode lists newest first by seq; aroundId jumps to a message, for example a search result. Catch-up mode (changedAfter) lists what was created or changed after a changeSeq, oldest change first, including deleted messages. Messages from students blocked either way or banned are left out.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
})

func (h *messageHandler) listMessages(ctx context.Context, in *listChatMessagesInput) (*listChatMessagesOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, newer, err := h.chat.listMessages(ctx, messageQuery{
		ViewerID:       viewerID,
		ConversationID: in.ID,
		Cursor:         in.Cursor,
		ChangedAfter:   in.ChangedAfter,
		AroundID:       in.AroundID,
		Limit:          in.Limit,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listChatMessagesOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	out.Body.NewerCursor = newer
	return out, nil
}

type searchChatMessagesInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
	Q  string    `query:"q" required:"true" minLength:"3" maxLength:"200" example:"exam room" doc:"1 to 5 words of at least 3 characters each; every word must appear in the message, case and accents ignored"`
	httpapi.PageQuery
}

type searchChatMessagesOutput struct {
	Body struct {
		Items      []Message `json:"items"`
		NextCursor *string   `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get older matches; null on the last page"`
	}
}

var searchChatMessagesOperation = auth.Authenticated(huma.Operation{
	OperationID: "searchChatMessages",
	Method:      http.MethodGet,
	Path:        "/chat/conversations/{id}/messages/search",
	Summary:     "Search the text of messages in a conversation",
	Description: "Matches newest first by seq, without ranking; open a match with listChatMessages and aroundId. Deleted messages and messages from students blocked either way or banned are never returned. At most 20 searches per minute; a search that takes over 2 seconds answers 422 search_too_broad.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
})

func (h *messageHandler) searchMessages(ctx context.Context, in *searchChatMessagesInput) (*searchChatMessagesOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.chat.searchMessages(ctx, searchQuery{
		ViewerID:       viewerID,
		ConversationID: in.ID,
		Q:              in.Q,
		Cursor:         in.Cursor,
		Limit:          in.Limit,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &searchChatMessagesOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type sendChatMessageInput struct {
	ID             uuid.UUID `path:"id" format:"uuid"`
	IdempotencyKey string    `header:"Idempotency-Key" required:"true" minLength:"36" maxLength:"36" doc:"A UUID, stored as the message's clientId. Repeating the request with the same key and body returns the stored message"`
	Body           struct {
		Body          string           `json:"body,omitempty" maxLength:"16000" doc:"Up to 4000 characters after HTML is stripped; may be empty only with attachments"`
		AttachmentIDs []uuid.UUID      `json:"attachmentIds,omitempty" maxItems:"5" uniqueItems:"true" doc:"Uploads of kind chat, shown in this order: images and files in any mix, up to 5"`
		NoPreview     bool             `json:"noPreview,omitempty" doc:"Do not preview the first link of the body"`
		Poll          *pollRequest     `json:"poll,omitempty" doc:"Send a poll instead of text; body and attachmentIds must then be empty"`
		Event         *eventRequest    `json:"event,omitempty" doc:"Send an event that members answer with going, maybe or no; groups only, and body and attachmentIds must then be empty"`
		Location      *locationRequest `json:"location,omitempty" doc:"Send a place, or a live location for one hour; body and attachmentIds must then be empty"`
		Card          *cardRequest     `json:"card,omitempty" doc:"Share a post, course, notes or student profile the sender can see (404 otherwise); body and attachmentIds must then be empty"`
		ReplyToID     *uuid.UUID       `json:"replyToId,omitempty" format:"uuid" doc:"Answer this message of the same conversation (400 otherwise); a deleted message or one the sender cannot see is 404"`
		ForwardOfID   *uuid.UUID       `json:"forwardOfId,omitempty" format:"uuid" doc:"Forward this message from any conversation of the sender: text with its images and files, a card or a location (a live one as its last place). Body, attachments and cards must then be empty; polls, events and system messages cannot be forwarded"`
	}
}

type sendChatMessageOutput struct {
	Replayed string `header:"Idempotent-Replayed" doc:"true when the message was stored by an earlier request with the same key"`
	Body     Message
}

var sendChatMessageOperation = auth.Authenticated(huma.Operation{
	OperationID:   "sendChatMessage",
	Method:        http.MethodPost,
	Path:          "/chat/conversations/{id}/messages",
	Summary:       "Send, answer or forward a text message with up to 5 images or files, a poll, an event, a location or a card",
	Description:   "A message carries up to 5 attachments, images and files in any mix, in the order given. Same key and body: 201 with the stored message; same key, other body: 422; same key after the message was deleted: 410. At most 30 messages per minute.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusGone, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
})

func (h *messageHandler) sendMessage(ctx context.Context, in *sendChatMessageInput) (*sendChatMessageOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	message, replayed, err := h.chat.sendMessage(ctx, userID, sendChange{
		ConversationID: in.ID,
		Body:           in.Body.Body,
		AttachmentIDs:  in.Body.AttachmentIDs,
		NoPreview:      in.Body.NoPreview,
		Poll:           in.Body.Poll.change(),
		Event:          in.Body.Event.change(),
		Location:       in.Body.Location.change(),
		Card:           in.Body.Card.change(),
		ReplyToID:      in.Body.ReplyToID,
		ForwardOfID:    in.Body.ForwardOfID,
		Key:            in.IdempotencyKey,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &sendChatMessageOutput{Body: *message}
	if replayed {
		out.Replayed = "true"
	}
	return out, nil
}

type getChatMessageInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type getChatMessageOutput struct {
	Body Message
}

var getChatMessageOperation = auth.Authenticated(huma.Operation{
	OperationID: "getChatMessage",
	Method:      http.MethodGet,
	Path:        "/chat/messages/{id}",
	Summary:     "Get one message with fresh attachment URLs",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusNotFound},
})

func (h *messageHandler) getMessage(ctx context.Context, in *getChatMessageInput) (*getChatMessageOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	message, err := h.chat.getMessage(ctx, viewerID, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getChatMessageOutput{Body: *message}, nil
}

type editChatMessageInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Body      string `json:"body" maxLength:"16000" doc:"The new text, up to 4000 characters after HTML is stripped; may be empty only when the message has attachments"`
		NoPreview bool   `json:"noPreview,omitempty" doc:"Do not preview the first link of the new text"`
	}
}

type editChatMessageOutput struct {
	Body Message
}

var editChatMessageOperation = auth.Authenticated(huma.Operation{
	OperationID: "editChatMessage",
	Method:      http.MethodPatch,
	Path:        "/chat/messages/{id}",
	Summary:     "Change the text of one of the caller's messages",
	Description: "Text messages only, forwarded ones excluded, with no time limit; editedAt tells everyone when. Sending the current text again changes nothing. Edits count towards the 30 messages per minute.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusTooManyRequests},
})

func (h *messageHandler) editMessage(ctx context.Context, in *editChatMessageInput) (*editChatMessageOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	message, err := h.chat.editMessage(ctx, userID, editChange{MessageID: in.ID, Body: in.Body.Body, NoPreview: in.Body.NoPreview})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &editChatMessageOutput{Body: *message}, nil
}

type deleteChatMessageInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteChatMessageOperation = auth.Authenticated(huma.Operation{
	OperationID:   "deleteChatMessage",
	Method:        http.MethodDelete,
	Path:          "/chat/messages/{id}",
	Summary:       "Delete one of the caller's messages for everyone",
	Description:   "The message stays as an empty tombstone so positions do not change; its text, images and files are removed. Deleting a deleted message succeeds.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusForbidden, http.StatusNotFound},
})

func (h *messageHandler) deleteMessage(ctx context.Context, in *deleteChatMessageInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.chat.deleteMessage(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
