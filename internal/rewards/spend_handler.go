package rewards

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
)

type spendHandler struct {
	rewards Module
}

func (SpendReason) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{SpendNameColor, SpendPostFrame, SpendChatColor, SpendSuperLike, SpendItem, SpendGift}
	return schema
}

type CoinSpend struct {
	Reason    SpendReason `json:"reason" doc:"What the coins paid for. name_color: a new name colour. post_frame: a frame on a post. chat_color: a new message colour in a conversation. super_like: a super like. item: something from the shop. gift: an item for another student. More values may be added; show a generic label for unknown ones."`
	ItemKind  *ItemKind   `json:"itemKind" nullable:"true" doc:"The bought item's kind; null unless reason is item or gift"`
	ItemValue *string     `json:"itemValue" nullable:"true" doc:"The bought item's emoji or frame key; null unless reason is item or gift" example:"🐸"`
	Amount    int         `json:"amount" minimum:"1" example:"100"`
	CreatedAt time.Time   `json:"createdAt"`
}

type listMyCoinSpendsInput struct {
	httpapi.PageQuery
}

type listMyCoinSpendsOutput struct {
	Body struct {
		Items      []CoinSpend `json:"items"`
		NextCursor *string     `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

var listMyCoinSpendsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listMyCoinSpends",
	Method:      http.MethodGet,
	Path:        "/rewards/me/spends",
	Summary:     "List what the logged-in student spent coins on",
	Description: "Newest first, paginated by cursor. What cost 0 coins is left out.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *spendHandler) listMyCoinSpends(ctx context.Context, in *listMyCoinSpendsInput) (*listMyCoinSpendsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.rewards.spends(ctx, userID, in.Cursor, in.Limit)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listMyCoinSpendsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}
