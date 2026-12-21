package rewards

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
)

type styleHandler struct {
	rewards Module
}

type StudentStyle struct {
	NameHue    *int    `json:"nameHue" nullable:"true" minimum:"0" maximum:"359" doc:"Hue of the student's name in degrees; the app picks the lightness, so the name stays readable. Null for the default colour" example:"340"`
	MessageHue *int    `json:"messageHue" nullable:"true" minimum:"0" maximum:"359" doc:"Hue of the student's message bubbles in every conversation, seen by everyone; the app picks the lightness. Null for the default colour" example:"200"`
	Badge      *string `json:"badge" nullable:"true" doc:"Emoji shown beside the name; null without one" example:"🐸"`
	Frame      *string `json:"frame" nullable:"true" doc:"Key of the frame picture around the avatar; null without one, and show none for a key the app does not have" example:"cat_ears"`
}

type setMyNameColorInput struct {
	Body struct {
		Hue   int `json:"hue" minimum:"0" maximum:"359" doc:"Hue in degrees" example:"340"`
		Price int `json:"price" minimum:"0" doc:"The price the student saw"`
	}
}

var setMyNameColorOperation = auth.Authenticated(huma.Operation{
	OperationID: "setMyNameColor",
	Method:      http.MethodPut,
	Path:        "/rewards/me/name-color",
	Summary:     "Buy a colour for the logged-in student's name",
	Description: "Every new colour costs the name_color rate; sending the current one again changes nothing and is free. A balance below the price is 409 not_enough_coins, and a price other than the current one is 409 price_changed; neither takes coins.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest, http.StatusConflict},
})

func (h *styleHandler) setMyNameColor(ctx context.Context, in *setMyNameColorInput) (*coinBalanceOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	coins, err := h.rewards.setColor(ctx, userID, nameColor, in.Body.Hue, in.Body.Price)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &coinBalanceOutput{Body: CoinBalance{Coins: coins}}, nil
}

var removeMyNameColorOperation = auth.Authenticated(huma.Operation{
	OperationID:   "removeMyNameColor",
	Method:        http.MethodDelete,
	Path:          "/rewards/me/name-color",
	Summary:       "Return the logged-in student's name to the default colour",
	Description:   "Free, and gives no coins back. Removing it again succeeds.",
	Tags:          []string{"rewards"},
	DefaultStatus: http.StatusNoContent,
})

func (h *styleHandler) removeMyNameColor(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.rewards.removeColor(ctx, userID, nameColor); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var setMyMessageColorOperation = auth.Authenticated(huma.Operation{
	OperationID: "setMyMessageColor",
	Method:      http.MethodPut,
	Path:        "/rewards/me/message-color",
	Summary:     "Buy a colour for the logged-in student's message bubbles",
	Description: "The same in every conversation, and everyone sees it; nobody is notified. Every new colour costs the chat_color rate; sending the current one again changes nothing and is free. A balance below the price is 409 not_enough_coins, and a price other than the current one is 409 price_changed; neither takes coins.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest, http.StatusConflict},
})

func (h *styleHandler) setMyMessageColor(ctx context.Context, in *setMyNameColorInput) (*coinBalanceOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	coins, err := h.rewards.setColor(ctx, userID, messageColor, in.Body.Hue, in.Body.Price)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &coinBalanceOutput{Body: CoinBalance{Coins: coins}}, nil
}

var removeMyMessageColorOperation = auth.Authenticated(huma.Operation{
	OperationID:   "removeMyMessageColor",
	Method:        http.MethodDelete,
	Path:          "/rewards/me/message-color",
	Summary:       "Return the logged-in student's message bubbles to the default colour",
	Description:   "Free, and gives no coins back. Removing it again succeeds.",
	Tags:          []string{"rewards"},
	DefaultStatus: http.StatusNoContent,
})

func (h *styleHandler) removeMyMessageColor(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.rewards.removeColor(ctx, userID, messageColor); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var wearShopItemOperation = auth.Authenticated(huma.Operation{
	OperationID:   "wearShopItem",
	Method:        http.MethodPut,
	Path:          "/rewards/me/items/{id}/worn",
	Summary:       "Put on an owned badge or avatar frame",
	Description:   "Replaces the one of the same kind worn before. An item the student does not own is 404.",
	Tags:          []string{"rewards"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
})

func (h *styleHandler) wearShopItem(ctx context.Context, in *shopItemInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.rewards.wearItem(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var takeOffShopItemOperation = auth.Authenticated(huma.Operation{
	OperationID:   "takeOffShopItem",
	Method:        http.MethodDelete,
	Path:          "/rewards/me/items/{id}/worn",
	Summary:       "Take off a badge or avatar frame",
	Description:   "The student still owns it. Taking off an item that is not worn succeeds.",
	Tags:          []string{"rewards"},
	DefaultStatus: http.StatusNoContent,
})

func (h *styleHandler) takeOffShopItem(ctx context.Context, in *shopItemInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.rewards.takeOffItem(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
