package rewards

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type itemHandler struct {
	rewards Module
}

func (ItemKind) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{ItemBadge, ItemFrame, ItemPerk}
	return schema
}

type ShopItem struct {
	ID        uuid.UUID  `json:"id" format:"uuid"`
	Kind      ItemKind   `json:"kind" doc:"badge: an emoji beside the name. frame: a picture around the avatar. perk: a right, not worn"`
	Value     string     `json:"value" doc:"The badge's emoji, the key of a frame picture the apps ship, or the perk: gif_avatar allows a GIF as the avatar" example:"🐸"`
	Price     int        `json:"price" minimum:"0" example:"150"`
	OnSale    bool       `json:"onSale" doc:"False keeps the item out of the shop; students who own it keep it"`
	StartsAt  *time.Time `json:"startsAt" nullable:"true" doc:"Null when the sale has no start date"`
	EndsAt    *time.Time `json:"endsAt" nullable:"true" doc:"Null when the sale has no end date"`
	CreatedAt time.Time  `json:"createdAt"`
}

type MyShopItem struct {
	ID     uuid.UUID  `json:"id" format:"uuid"`
	Kind   ItemKind   `json:"kind" doc:"badge: an emoji beside the name. frame: a picture around the avatar. perk: a right the student keeps, never worn. More kinds may be added; skip unknown ones."`
	Value  string     `json:"value" doc:"The badge's emoji, or the key of a frame picture; skip a frame the app does not have. The perk gif_avatar allows a GIF as the avatar" example:"🐸"`
	Price  int        `json:"price" minimum:"0" example:"150"`
	EndsAt *time.Time `json:"endsAt" nullable:"true" doc:"When the sale ends; null when it has no end date"`
	Owned  bool       `json:"owned"`
	Worn   bool       `json:"worn" doc:"True while other students see it on the student"`
}

type shopItemInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type shopItemOutput struct {
	Body ShopItem
}

type listShopItemsInput struct {
	httpapi.PageQuery
}

type listShopItemsOutput struct {
	Body struct {
		Items      []ShopItem `json:"items"`
		NextCursor *string    `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

type listMyShopItemsOutput struct {
	Body struct {
		Items      []MyShopItem `json:"items"`
		NextCursor *string      `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

type ShopItemTerms struct {
	Price    int        `json:"price" minimum:"0" maximum:"10000" example:"150"`
	OnSale   bool       `json:"onSale"`
	StartsAt *time.Time `json:"startsAt,omitempty"`
	EndsAt   *time.Time `json:"endsAt,omitempty" doc:"Must be after startsAt"`
}

func (t ShopItemTerms) terms() itemTerms {
	return itemTerms(t)
}

type createShopItemInput struct {
	Body struct {
		Kind  string `json:"kind" enum:"badge,frame" doc:"Set once"`
		Value string `json:"value" minLength:"1" maxLength:"64" doc:"Set once. An emoji for a badge; the key of a frame picture the apps ship, in lowercase letters, digits and underscores, for a frame" example:"🐸"`
		ShopItemTerms
	}
}

type replaceShopItemInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body ShopItemTerms
}

type buyShopItemInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Price int `json:"price" minimum:"0" doc:"The price the student saw"`
	}
}

type CoinBalance struct {
	Coins int `json:"coins" minimum:"0" doc:"The student's balance now" example:"40"`
}

type coinBalanceOutput struct {
	Body CoinBalance
}

var listShopItemsOperation = auth.Authorized(huma.Operation{
	OperationID: "listShopItems",
	Method:      http.MethodGet,
	Path:        "/rewards/items",
	Summary:     "List every shop item, those not on sale included",
	Description: "Newest first. Admins only.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest},
}, auth.PermissionRewards)

func (h *itemHandler) listShopItems(ctx context.Context, in *listShopItemsInput) (*listShopItemsOutput, error) {
	items, next, err := h.rewards.listItems(ctx, itemQuery{Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listShopItemsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

var createShopItemOperation = auth.Authorized(huma.Operation{
	OperationID:   "createShopItem",
	Method:        http.MethodPost,
	Path:          "/rewards/items",
	Summary:       "Add a badge or an avatar frame to the shop",
	Description:   "Kind and value cannot change later, and each value exists once: 409 item_exists. Admins only.",
	Tags:          []string{"rewards"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusConflict},
}, auth.PermissionRewards)

func (h *itemHandler) createShopItem(ctx context.Context, in *createShopItemInput) (*shopItemOutput, error) {
	item, err := h.rewards.createItem(ctx, ItemKind(in.Body.Kind), in.Body.Value, in.Body.terms())
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &shopItemOutput{Body: *item}, nil
}

var getShopItemOperation = auth.Authorized(huma.Operation{
	OperationID: "getShopItem",
	Method:      http.MethodGet,
	Path:        "/rewards/items/{id}",
	Summary:     "Get a shop item",
	Description: "Items not on sale too. Admins only.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusNotFound},
}, auth.PermissionRewards)

func (h *itemHandler) getShopItem(ctx context.Context, in *shopItemInput) (*shopItemOutput, error) {
	item, err := h.rewards.item(ctx, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &shopItemOutput{Body: *item}, nil
}

var replaceShopItemOperation = auth.Authorized(huma.Operation{
	OperationID: "replaceShopItem",
	Method:      http.MethodPut,
	Path:        "/rewards/items/{id}",
	Summary:     "Set a shop item's price, sale dates and whether it is on sale",
	Description: "Replaces all of them: a date left out is removed. Students who own the item keep it. Admins only.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
}, auth.PermissionRewards)

func (h *itemHandler) replaceShopItem(ctx context.Context, in *replaceShopItemInput) (*shopItemOutput, error) {
	item, err := h.rewards.replaceItem(ctx, in.ID, in.Body.terms())
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &shopItemOutput{Body: *item}, nil
}

var listMyShopItemsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listMyShopItems",
	Method:      http.MethodGet,
	Path:        "/rewards/me/items",
	Summary:     "List the shop items on sale now and those the logged-in student owns",
	Description: "Newest first. An owned item stays in the list after its sale ends. With kind, only items of that kind, so each shelf of the shop pages on its own.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest},
})

type listMyShopItemsInput struct {
	httpapi.PageQuery
	Kind string `query:"kind" enum:"badge,frame,perk" doc:"Only items of this kind; omit for all"`
}

func (h *itemHandler) listMyShopItems(ctx context.Context, in *listMyShopItemsInput) (*listMyShopItemsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.rewards.myItems(ctx, userID, itemQuery{Cursor: in.Cursor, Limit: in.Limit, Kind: ItemKind(in.Kind)})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listMyShopItemsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

var buyShopItemOperation = auth.Authenticated(huma.Operation{
	OperationID: "buyShopItem",
	Method:      http.MethodPut,
	Path:        "/rewards/me/items/{id}",
	Summary:     "Buy a shop item",
	Description: "Buying an owned item again succeeds and costs nothing. A balance below the price is 409 not_enough_coins, and a price other than the current one is 409 price_changed; neither takes coins. An item not on sale is 404.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
})

func (h *itemHandler) buyShopItem(ctx context.Context, in *buyShopItemInput) (*coinBalanceOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	coins, err := h.rewards.buyItem(ctx, userID, in.ID, in.Body.Price)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &coinBalanceOutput{Body: CoinBalance{Coins: coins}}, nil
}
