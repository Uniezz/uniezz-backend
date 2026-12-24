package chat

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type typingHandler struct {
	chat Module
}

type sendChatTypingInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var sendChatTypingOperation = auth.Authenticated(huma.Operation{
	OperationID:   "sendChatTyping",
	Method:        http.MethodPost,
	Path:          "/chat/conversations/{id}/typing",
	Summary:       "Tell the other members that the caller is typing in a conversation",
	Description:   "Send it about every 5 seconds while typing; other members receive a typing event with the student and should hide the indicator 6 seconds after the last one. Nothing is stored; repeats within 3 seconds and message requests not yet accepted are ignored.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
})

func (h *typingHandler) sendTyping(ctx context.Context, in *sendChatTypingInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.chat.sendTyping(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
