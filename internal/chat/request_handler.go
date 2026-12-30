package chat

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type requestHandler struct {
	chat Module
}

type listChatRequestsInput struct {
	httpapi.PageQuery
	Q string `query:"q" maxLength:"200" example:"Jan" doc:"Up to 5 words of at least 3 characters; every word must appear in the sender's name or username, case and accents ignored; blank means no search"`
}

type listChatRequestsOutput struct {
	Body struct {
		Items      []Conversation `json:"items"`
		NextCursor *string        `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

var listChatRequestsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listChatRequests",
	Method:      http.MethodGet,
	Path:        "/chat/requests",
	Summary:     "List the message requests sent to the logged-in student",
	Description: "Pending requests that hold a message, newest first, paginated by cursor. Declined requests and requests from students blocked either way are left out.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *requestHandler) listRequests(ctx context.Context, in *listChatRequestsInput) (*listChatRequestsOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.chat.listConversations(ctx, conversationQuery{ViewerID: viewerID, Requests: true, Search: in.Q, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listChatRequestsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type listChatSuggestionsOutput struct {
	Body struct {
		Items []Student `json:"items"`
	}
}

var listChatSuggestionsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listChatSuggestions",
	Method:      http.MethodGet,
	Path:        "/chat/requests/suggestions",
	Summary:     "Suggest students for the logged-in student to send a first message to",
	Description: "A fixed-size answer without a cursor: up to 5 random students who accept a message request from the caller and have no conversation with them yet, mostly of the other gender. Each call may return different students. Empty for a caller who has not verified their student status.",
	Tags:        []string{"chat"},
})

func (h *requestHandler) listSuggestions(ctx context.Context, _ *struct{}) (*listChatSuggestionsOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, err := h.chat.suggestStudents(ctx, viewerID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listChatSuggestionsOutput{}
	out.Body.Items = items
	return out, nil
}

type createChatRequestInput struct {
	IdempotencyKey string `header:"Idempotency-Key" minLength:"36" maxLength:"36" doc:"A UUID. Repeating the request with the same key and body returns the conversation the first one created"`
	Body           struct {
		UserID uuid.UUID `json:"userId" format:"uuid" doc:"A student who is not one of your Connections and has no conversation with you yet"`
		Body   string    `json:"body" maxLength:"16000" doc:"The first message: 1–4000 characters after HTML is stripped, without links" example:"Hej, chodzimy razem na analizę?"`
	}
}

type createChatRequestOutput struct {
	Replayed string `header:"Idempotent-Replayed" doc:"true when the request was created by an earlier call with the same key"`
	Body     Conversation
}

var createChatRequestOperation = auth.Authenticated(huma.Operation{
	OperationID:   "createChatRequest",
	Method:        http.MethodPost,
	Path:          "/chat/requests",
	Summary:       "Send a message request to a student",
	Description:   "Creates the conversation together with its first message, so nothing is created before the caller writes. At most 20 requests a day. Students who do not accept messages from the caller, blocked either way, banned or unknown answer 404; a Connection or an existing conversation answers 409 conversation_exists.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
})

func (h *requestHandler) createRequest(ctx context.Context, in *createChatRequestInput) (*createChatRequestOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, replayed, err := h.chat.createRequest(ctx, userID, requestChange{
		RecipientID: in.Body.UserID,
		Body:        in.Body.Body,
		Key:         in.IdempotencyKey,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &createChatRequestOutput{Body: *conversation}
	if replayed {
		out.Replayed = "true"
	}
	return out, nil
}

type acceptChatRequestInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type acceptChatRequestOutput struct {
	Body Conversation
}

var acceptChatRequestOperation = auth.Authenticated(huma.Operation{
	OperationID: "acceptChatRequest",
	Method:      http.MethodPut,
	Path:        "/chat/requests/{id}/acceptance",
	Summary:     "Accept a message request sent to the logged-in student",
	Description: "Turns the request into a normal conversation; replying to it does the same. Accepting it again changes nothing.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusNotFound},
})

func (h *requestHandler) acceptRequest(ctx context.Context, in *acceptChatRequestInput) (*acceptChatRequestOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, err := h.chat.acceptRequest(ctx, viewerID, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &acceptChatRequestOutput{Body: *conversation}, nil
}

type declineChatRequestInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var declineChatRequestOperation = auth.Authenticated(huma.Operation{
	OperationID:   "declineChatRequest",
	Method:        http.MethodDelete,
	Path:          "/chat/requests/{id}",
	Summary:       "Decline a message request sent to the logged-in student",
	Description:   "The request disappears for the caller; its sender is not told and still sees it as pending. Declining it again succeeds.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
})

func (h *requestHandler) declineRequest(ctx context.Context, in *declineChatRequestInput) (*struct{}, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.chat.declineRequest(ctx, viewerID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
