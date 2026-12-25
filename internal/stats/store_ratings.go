package stats

import (
	"context"
	"sync"

	"github.com/Uniezz/uniezz-backend/internal/stores"
	"github.com/Uniezz/uniezz-backend/internal/telemetry"
)

func (m Module) storeRatings(ctx context.Context) []StoreRating {
	var apple, google *stores.Rating
	var appleErr, googleErr error
	var wg sync.WaitGroup
	wg.Go(func() { apple, appleErr = m.stores.AppStore(ctx) })
	wg.Go(func() { google, googleErr = m.stores.GooglePlay(ctx) })
	wg.Wait()

	ratings := make([]StoreRating, 0, 2)
	if appleErr != nil {
		telemetry.ReportError(ctx, "read app store rating", appleErr)
	} else {
		ratings = append(ratings, storeRating(StoreAppStore, apple))
	}
	if googleErr != nil {
		telemetry.ReportError(ctx, "read google play rating", googleErr)
	} else {
		ratings = append(ratings, storeRating(StoreGooglePlay, google))
	}
	return ratings
}

func storeRating(store Store, rating *stores.Rating) StoreRating {
	if rating == nil {
		return StoreRating{Store: store}
	}
	return StoreRating{Store: store, Average: &rating.Average, Count: rating.Count}
}
