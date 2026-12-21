package chat

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type colorHandler struct {
	chat Module
}

type setChatConversationColorInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Hue   int `json:"hue" minimum:"0" maximum:"359" doc:"Hue in degrees" example:"200"`
		Price int `json:"price" minimum:"0" doc:"The price the student saw"`
	}
}

type setChatConversationColorOutput struct {
	Body Conversation
}

var setChatConversationColorOperation = auth.Authenticated(huma.Operation{
	OperationID: "setChatConversationColor",
	Method:      http.MethodPut,
	Path:        "/chat/conversations/{id}/color",
	Summary:     "Buy a message colour for a conversation",
	Description: "Everyone in the conversation sees it, and gets a system message. The owner sets it in a group, either student in a direct conversation; a message request must be accepted first: 409 request_pending. Every new colour costs the chat_color rate; sending the current one again changes nothing and is free. A balance below the price is 409 not_enough_coins, and a price other than the current one is 409 price_changed; neither takes coins.",
	Tags:        []string{"chat"},
	Errors:      []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
})

func (h *colorHandler) setColor(ctx context.Context, in *setChatConversationColorInput) (*setChatConversationColorOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	conversation, err := h.chat.setColor(ctx, userID, in.ID, in.Body.Hue, in.Body.Price)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &setChatConversationColorOutput{Body: *conversation}, nil
}

type removeChatConversationColorInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var removeChatConversationColorOperation = auth.Authenticated(huma.Operation{
	OperationID:   "removeChatConversationColor",
	Method:        http.MethodDelete,
	Path:          "/chat/conversations/{id}/color",
	Summary:       "Return a conversation to the default message colour",
	Description:   "Free, and gives no coins back. Those who may set the colour may remove it. Succeeds when the conversation has none.",
	Tags:          []string{"chat"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
})

func (h *colorHandler) removeColor(ctx context.Context, in *removeChatConversationColorInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.chat.changeColor(ctx, userID, in.ID, nil, 0); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
