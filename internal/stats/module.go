// Package stats shows staff how uniezz is doing: how many students joined, who
// was active each day, which features they use and how the stores rate the app. It stores nothing itself.
package stats

import (
	"context"
	"encoding/json"

	"github.com/Uniezz/uniezz-backend/internal/posthog"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/stores"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

var (
	_ profileService = profile.Module{}
	_ requestLog     = posthog.Client{}
	_ storeService   = stores.Client{}
)

type profileService interface {
	Growth(ctx context.Context) ([]profile.GrowthDay, error)
	Summaries(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]profile.ProfileSummary, error)
}

type requestLog interface {
	Query(ctx context.Context, query string) ([][]json.RawMessage, error)
}

type storeService interface {
	AppStore(ctx context.Context) (*stores.Rating, error)
	GooglePlay(ctx context.Context) (*stores.Rating, error)
}

type Module struct {
	profiles profileService
	requests requestLog
	stores   storeService
	env      string
}

// New takes the environment whose request log is read, as it is named in the log.
func New(profiles profileService, requests requestLog, storeModule storeService, env string) Module {
	return Module{profiles: profiles, requests: requests, stores: storeModule, env: env}
}

func (m Module) Register(api huma.API) {
	h := &statsHandler{stats: m}
	huma.Register(api, getGrowthOperation, h.getGrowth)
	huma.Register(api, getActivityOperation, h.getActivity)
	huma.Register(api, listFeatureUsageOperation, h.listFeatureUsage)
	huma.Register(api, listStoreRatingsOperation, h.listStoreRatings)
}
