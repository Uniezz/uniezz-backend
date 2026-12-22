package rewards

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/danielgtaylor/huma/v2"
)

type rateHandler struct {
	rewards Module
}

type RateKind string

const (
	RateReward RateKind = "reward"
	RatePrice  RateKind = "price"
)

func (RateKey) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{
		ReasonWelcome, ReasonLikeGiven, ReasonLikeReceived, ReasonComment, ReasonProfileComplete, ReasonBirthDate,
		ReasonReferral, ReasonReferralJoined, ReasonDailyQuests, ReasonFAQApproved,
		ReasonCourseRated, ReasonProfessorRated, ReasonFileUploaded, ReasonDormReviewed, SpendNameColor, SpendPostFrame, SpendChatColor, SpendSuperLike,
	}
	return schema
}

type CoinRate struct {
	Key    RateKey  `json:"key" doc:"A reason of a coin grant for a reward, or of a coin spend for a price. More values may be added; skip unknown ones."`
	Kind   RateKind `json:"kind" enum:"reward,price" doc:"reward: what the action pays. price: what it costs"`
	Amount int      `json:"amount" minimum:"0" doc:"0 pays or costs nothing" example:"50"`
}

type listCoinRatesOutput struct {
	Body struct {
		Items []CoinRate `json:"items"`
	}
}

type updateCoinRateInput struct {
	Key  RateKey `path:"key" maxLength:"32" example:"referral"`
	Body struct {
		Amount int `json:"amount" minimum:"0" maximum:"10000" doc:"At most 1000 for a reward and 10000 for a price"`
	}
}

type updateCoinRateOutput struct {
	Body CoinRate
}

var listCoinRatesOperation = auth.Authenticated(huma.Operation{
	OperationID: "listCoinRates",
	Method:      http.MethodGet,
	Path:        "/rewards/rates",
	Summary:     "List what each action pays and each paid action costs in coins",
	Description: "The whole list, without pages. Challenges and shop items carry their own reward and price.",
	Tags:        []string{"rewards"},
})

func (h *rateHandler) listCoinRates(ctx context.Context, _ *struct{}) (*listCoinRatesOutput, error) {
	items, err := h.rewards.coinRates(ctx)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listCoinRatesOutput{}
	out.Body.Items = items
	return out, nil
}

var updateCoinRateOperation = auth.Authorized(huma.Operation{
	OperationID: "updateCoinRate",
	Method:      http.MethodPut,
	Path:        "/rewards/rates/{key}",
	Summary:     "Set what an action pays or costs in coins",
	Description: "Applies to actions done after the change; coins already paid or spent stay. Admins only.",
	Tags:        []string{"rewards"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
}, auth.PermissionRewards)

func (h *rateHandler) updateCoinRate(ctx context.Context, in *updateCoinRateInput) (*updateCoinRateOutput, error) {
	rate, err := h.rewards.updateCoinRate(ctx, in.Key, in.Body.Amount)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &updateCoinRateOutput{Body: *rate}, nil
}
