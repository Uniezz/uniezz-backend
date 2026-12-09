package housing

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/apify"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

const (
	importGoogleTimeout  = 6 * time.Minute
	importGoogleAttempts = 2
	maxImportedPhotos    = 30
)

type ImportGooglePlaceArgs struct {
	DormID  uuid.UUID `json:"dormId"`
	ActorID uuid.UUID `json:"actorId"`
}

func (ImportGooglePlaceArgs) Kind() string { return "housing.import-google-place.v1" }

func (m Module) importGooglePlace(ctx context.Context, args ImportGooglePlaceArgs) error {
	if !m.places.Enabled() {
		slog.WarnContext(ctx, "google maps import skipped, apify token not configured", slog.String("dorm_id", args.DormID.String()))
		return nil
	}
	dorm, err := m.dorms.get(ctx, nil, args.DormID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if dorm.GoogleMapsURL == nil {
		return nil
	}
	mapsURL := *dorm.GoogleMapsURL

	place, err := m.places.Place(ctx, mapsURL)
	if errors.Is(err, apify.ErrPlaceNotFound) || errors.Is(err, apify.ErrRejected) {
		return jobs.Permanent(err)
	}
	if err != nil {
		return err
	}

	found := false
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		found, err = m.dorms.fillFromGoogle(ctx, args.DormID, mapsURL, googlePlaceFields(place))
		if err != nil || !found {
			return err
		}
		return m.googleReviews.saveMany(ctx, args.DormID, googleReviewsOf(place))
	})
	if err != nil || !found {
		return err
	}

	added, err := m.importGooglePhotos(ctx, args, googlePhotoURLs(place))
	if err != nil || added == 0 {
		return err
	}
	return m.jobs.Enqueue(ctx, AnnouncePhotosArgs{DormID: args.DormID, Added: added})
}

func (m Module) importGooglePhotos(ctx context.Context, args ImportGooglePlaceArgs, urls []string) (int, error) {
	known, err := m.photos.sourceURLs(ctx, args.DormID)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, url := range urls {
		if slices.Contains(known, url) {
			continue
		}
		mediaID, err := m.media.Import(ctx, args.ActorID, media.KindDorm, url)
		if err != nil {
			slog.WarnContext(ctx, "import google maps photo", slog.String("dorm_id", args.DormID.String()), slog.Any("error", err))
			continue
		}
		_, inserted, err := m.photos.create(ctx, photoFields{
			DormID:     args.DormID,
			MediaID:    mediaID,
			UploadedBy: args.ActorID,
			Source:     PhotoSourceGoogle,
			Status:     PhotoStatusPending,
			SourceURL:  &url,
		})
		if err != nil || !inserted {
			m.discardMedia(ctx, mediaID)
		}
		if errors.Is(err, ErrNotFound) {
			return added, nil
		}
		if err != nil {
			return added, err
		}
		if inserted {
			added++
		}
	}
	return added, nil
}

func (m Module) discardMedia(ctx context.Context, mediaID uuid.UUID) {
	if err := m.media.MarkDeleting(ctx, mediaID); err != nil {
		slog.WarnContext(ctx, "discard imported dorm photo", slog.String("media_id", mediaID.String()), slog.Any("error", err))
		return
	}
	if err := m.media.Delete(ctx, mediaID); err != nil {
		slog.WarnContext(ctx, "discard imported dorm photo, left for cleanup", slog.String("media_id", mediaID.String()), slog.Any("error", err))
	}
}

func googlePlaceFields(place apify.Place) googleFields {
	f := googleFields{PlaceID: place.PlaceID, ReviewCount: place.ReviewsCount}
	if address, err := cleanAddress(&place.Address); err == nil {
		f.Address = address
	}
	if place.Location != nil && place.Location.Lat >= -90 && place.Location.Lat <= 90 &&
		place.Location.Lng >= -180 && place.Location.Lng <= 180 {
		f.Latitude, f.Longitude = &place.Location.Lat, &place.Location.Lng
	}
	if place.TotalScore != nil && *place.TotalScore >= minRating && *place.TotalScore <= maxRating {
		score := math.Round(*place.TotalScore*10) / 10
		f.Rating = &score
	}
	return f
}

func googleReviewsOf(place apify.Place) []googleReviewFields {
	reviews := make([]googleReviewFields, 0, len(place.Reviews))
	for _, r := range place.Reviews {
		content := cleanGoogleReview(r.Text)
		if content == "" || r.Stars < minRating || r.Stars > maxRating || len(r.ReviewID) > maxGoogleReviewIDLength {
			continue
		}
		reviews = append(reviews, googleReviewFields{
			GoogleReviewID: r.ReviewID,
			Rating:         r.Stars,
			Content:        content,
			PublishedAt:    r.PublishedAt,
		})
	}
	return reviews
}

func googlePhotoURLs(place apify.Place) []string {
	candidates := slices.Clone(place.ImageURLs)
	for _, r := range place.Reviews {
		candidates = append(candidates, r.ReviewImageURLs...)
	}
	urls := make([]string, 0, min(len(candidates), maxImportedPhotos))
	for _, url := range candidates {
		if len(urls) == maxImportedPhotos {
			break
		}
		if url != "" && len(url) <= maxSourceURLLength && !slices.Contains(urls, url) {
			urls = append(urls, url)
		}
	}
	return urls
}
