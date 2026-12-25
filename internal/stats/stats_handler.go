package stats

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type statsHandler struct {
	stats Module
}

type Store string

const (
	StoreAppStore   Store = "app_store"
	StoreGooglePlay Store = "google_play"
)

type ActivityDay struct {
	Date       string      `json:"date" format:"date" example:"2026-12-24"`
	StudentIDs []uuid.UUID `json:"studentIds" doc:"Students who used the app or the website that day, in no order"`
}

type StoreRating struct {
	Store   Store    `json:"store" enum:"app_store,google_play"`
	Average *float64 `json:"average" nullable:"true" minimum:"1" maximum:"5" doc:"Null while the store shows no rating" example:"4.8"`
	Count   int      `json:"count" doc:"How many people rated the app; 0 while the store shows no rating" example:"12"`
}

type getGrowthOutput struct {
	Body struct {
		Items []profile.GrowthDay `json:"items"`
	}
}

var getGrowthOperation = auth.Authorized(huma.Operation{
	OperationID: "getGrowth",
	Method:      http.MethodGet,
	Path:        "/stats/growth",
	Summary:     "Get how many students joined each day",
	Description: "Every day from the first student to today, Europe/Warsaw, without a cursor. Deleted and banned accounts are left out of past days too.",
	Tags:        []string{"stats"},
}, auth.PermissionAudit)

func (h *statsHandler) getGrowth(ctx context.Context, _ *struct{}) (*getGrowthOutput, error) {
	days, err := h.stats.profiles.Growth(ctx)
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &getGrowthOutput{}
	out.Body.Items = days
	return out, nil
}

type getActivityOutput struct {
	Body struct {
		Items    []ActivityDay            `json:"items" doc:"Oldest first; a day without anyone is left out"`
		Students []profile.ProfileSummary `json:"students" doc:"Everyone named in the days, once, in no order"`
	}
}

var getActivityOperation = auth.Authorized(huma.Operation{
	OperationID: "getActivity",
	Method:      http.MethodGet,
	Path:        "/stats/activity",
	Summary:     "Get who used uniezz on each of the last 14 days",
	Description: "Read from the request log, which is kept for 14 days; days are Europe/Warsaw. Deleted accounts are left out. Answers 502 activity_unavailable when the log cannot be read.",
	Tags:        []string{"stats"},
	Errors:      []int{http.StatusBadGateway},
}, auth.PermissionAudit)

func (h *statsHandler) getActivity(ctx context.Context, _ *struct{}) (*getActivityOutput, error) {
	days, students, err := h.stats.activity(ctx)
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &getActivityOutput{}
	out.Body.Items = days
	out.Body.Students = students
	return out, nil
}

type listStoreRatingsOutput struct {
	Body struct {
		Items []StoreRating `json:"items"`
	}
}

var listStoreRatingsOperation = auth.Authorized(huma.Operation{
	OperationID: "listStoreRatings",
	Method:      http.MethodGet,
	Path:        "/stats/store-ratings",
	Summary:     "List the app's ratings in the stores",
	Description: "The public rating in Poland, one item per store. A store that cannot be read right now is left out.",
	Tags:        []string{"stats"},
}, auth.PermissionAudit)

func (h *statsHandler) listStoreRatings(ctx context.Context, _ *struct{}) (*listStoreRatingsOutput, error) {
	out := &listStoreRatingsOutput{}
	out.Body.Items = h.stats.storeRatings(ctx)
	return out, nil
}
