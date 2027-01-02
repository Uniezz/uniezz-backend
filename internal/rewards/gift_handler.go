package rewards

import (
	"context"
	"net/http"
	"strconv"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type giftHandler struct {
	rewards Module
}

type CoinGift struct {
	UserID  uuid.UUID `json:"userId" format:"uuid"`
	Amount  int       `json:"amount" example:"500"`
	Balance int       `json:"balance" doc:"The student's coins now" example:"620"`
}

type giveCoinsInput struct {
	IdempotencyKey uuid.UUID `header:"Idempotency-Key" required:"true" format:"uuid" doc:"A UUID. Repeating the request with the same key pays nothing more"`
	Body           struct {
		UserID uuid.UUID `json:"userId" format:"uuid"`
		Amount int       `json:"amount" minimum:"1" maximum:"1000000" example:"500"`
	}
}

type giveCoinsOutput struct {
	Replayed string `header:"Idempotent-Replayed" doc:"true when an earlier request with the same key gave the coins"`
	Body     CoinGift
}

var giveCoinsOperation = auth.Authorized(huma.Operation{
	OperationID:   "giveCoins",
	Method:        http.MethodPost,
	Path:          "/rewards/gifts",
	Summary:       "Give a student coins",
	Description:   "Adds the coins to the student's balance and to their history as staff_gift; the student is not notified. The same Idempotency-Key with another amount is 422 idempotency_key_reused.",
	Tags:          []string{"rewards"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity},
}, auth.PermissionRewards)

func (h *giftHandler) giveCoins(ctx context.Context, in *giveCoinsInput) (*giveCoinsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	gift, replayed, err := h.rewards.giveCoins(ctx, giftChange{
		Key:     in.IdempotencyKey,
		ActorID: userID,
		UserID:  in.Body.UserID,
		Amount:  in.Body.Amount,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &giveCoinsOutput{Replayed: strconv.FormatBool(replayed), Body: *gift}, nil
}
