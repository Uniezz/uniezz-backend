package chat

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type reactionHandler struct {
	chat Module
}

func (Emoji) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	values := make([]any, 0, len(emojis))
	for _, e := range emojis {
		values = append(values, e)
	}
	schema.Extensions["x-extensible-enum"] = values
	return schema
}

type ReactionCount struct {
	Emoji Emoji `json:"emoji" doc:"More emojis may be added; skip an unknown one"`
	Count int   `json:"count" doc:"Students who reacted with this emoji"`
	Mine  bool  `json:"mine" doc:"True when it is the viewer's reaction; false in stream events, so keep the value from your own reaction"`
}

type Reaction struct {
	Student   Student   `json:"student"`
	Emoji     Emoji     `json:"emoji"`
	ReactedAt time.Time `json:"reactedAt"`
}

type reactToChatMessageInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Emoji Emoji `json:"emoji" enum:"👍,👎,❤️,🔥,😂,😮,😢,🙏,👏,🎉,🤔,💯" doc:"Replaces the viewer's earlier reaction to this message"`
	}
}

type reactToChatMessageOutput struct {
	Body Message
}

var reactToChatMessageOperation = auth.Authenticated(huma.Operation{
	OperationID: "reactToChatMessage",
	Method:      http.MethodPut,
	Path:        "/chat/messages/{id}/reaction",
	Summary:     "Set the viewer's reaction to a message",
	Description: "One reaction per student and message; sending the current emoji again changes nothing. The message's author gets a push. At most 60 reactions per minute.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusTooManyRequests},
})

func (h *reactionHandler) react(ctx context.Context, in *reactToChatMessageInput) (*reactToChatMessageOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	message, err := h.chat.reactToMessage(ctx, userID, reactionChange{MessageID: in.ID, Emoji: in.Body.Emoji})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &reactToChatMessageOutput{Body: *message}, nil
}

type deleteMyChatReactionInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteMyChatReactionOperation = auth.Authenticated(huma.Operation{
	OperationID:   "deleteMyChatReaction",
	Method:        http.MethodDelete,
	Path:          "/chat/messages/{id}/reaction",
	Summary:       "Take back the viewer's reaction to a message",
	Description:   "Taking back a missing reaction succeeds.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusNoContent,
})

func (h *reactionHandler) deleteReaction(ctx context.Context, in *deleteMyChatReactionInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.chat.removeReaction(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type listChatReactionsInput struct {
	ID    uuid.UUID `path:"id" format:"uuid"`
	Emoji Emoji     `query:"emoji" enum:"👍,👎,❤️,🔥,😂,😮,😢,🙏,👏,🎉,🤔,💯" doc:"Only students who reacted with this emoji"`
	httpapi.PageQuery
}

type listChatReactionsOutput struct {
	Body struct {
		Items      []Reaction `json:"items"`
		NextCursor *string    `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get earlier reactions; null on the last page"`
	}
}

var listChatReactionsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listChatReactions",
	Method:      http.MethodGet,
	Path:        "/chat/messages/{id}/reactions",
	Summary:     "List who reacted to a message",
	Description: "Latest reaction first. Students blocked either way or banned are left out here but still counted in the message's reactions.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
})

func (h *reactionHandler) listReactions(ctx context.Context, in *listChatReactionsInput) (*listChatReactionsOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.chat.listReactions(ctx, reactionQuery{ViewerID: viewerID, MessageID: in.ID, Emoji: in.Emoji, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listChatReactionsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}
