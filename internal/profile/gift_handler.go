package profile

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type giftHandler struct {
	profile Module
}

type giftShopItemInput struct {
	ID     uuid.UUID `path:"id" format:"uuid"`
	ItemID uuid.UUID `path:"itemId" format:"uuid"`
	Body   struct {
		Price int `json:"price" minimum:"0" doc:"The price the student saw"`
	}
}

type giftShopItemOutput struct {
	Body rewards.CoinBalance
}

var giftShopItemOperation = auth.Authenticated(huma.Operation{
	OperationID: "giftShopItem",
	Method:      http.MethodPut,
	Path:        "/profiles/{id}/gifts/{itemId}",
	Summary:     "Buy a shop item for another student",
	Description: "The caller pays, the student owns the item and gets a gift notification. An account younger than 7 days is 403 account_too_new. An item the student already owns is 409 already_owned, a balance below the price 409 not_enough_coins and a price other than the current one 409 price_changed; none of them takes coins. A blocked or unknown student and an item not on sale are 404.",
	Tags:        []string{"profile"},
	Errors:      []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
})

func (h *giftHandler) giftShopItem(ctx context.Context, in *giftShopItemInput) (*giftShopItemOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	coins, err := h.profile.giveItem(ctx, giftChange{GiverID: userID, ReceiverID: in.ID, ItemID: in.ItemID, Price: in.Body.Price})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &giftShopItemOutput{Body: rewards.CoinBalance{Coins: coins}}, nil
}
