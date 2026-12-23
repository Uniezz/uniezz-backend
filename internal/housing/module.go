// Package housing owns the dorm catalogue: dorms that moderators describe,
// with prices, photos and nearby universities, and the reviews students write
// about them.
package housing

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/apify"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/telegram"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	createLimit  = 20
	createWindow = time.Hour
)

var (
	_ mediaService  = media.Module{}
	_ announcer     = telegram.Thread{}
	_ placeReader   = apify.Client{}
	_ limiter       = (*ratelimit.Limiter)(nil)
	_ translator    = translate.Client{}
	_ rewardService = rewards.Module{}
	_ notifier      = push.Module{}
)

type translator interface {
	Enabled() bool
	Translate(ctx context.Context, texts []string, source string, target translate.Language) ([]string, string, error)
}

type mediaService interface {
	CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkDeleting(ctx context.Context, mediaID uuid.UUID) error
	Delete(ctx context.Context, mediaID uuid.UUID) error
	URLOf(ctx context.Context, ref media.Ref) (string, error)
	URLOrNil(ctx context.Context, ref *media.Ref) *string
	Import(ctx context.Context, ownerUserID uuid.UUID, kind media.Kind, sourceURL string) (uuid.UUID, error)
}

type placeReader interface {
	Enabled() bool
	Place(ctx context.Context, mapsURL string) (apify.Place, error)
}

type announcer interface {
	Send(ctx context.Context, text string) error
}

type rewardService interface {
	Grant(ctx context.Context, userID uuid.UUID, reason rewards.Reason, refID, actorID *uuid.UUID) (int, error)
}

type notifier interface {
	Notify(ctx context.Context, args push.SendArgs) error
}

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx            database.Transactor
	dorms         *dormRepository
	reviews       *reviewRepository
	photos        *photoRepository
	googleReviews *googleReviewRepository
	translations  *translationRepository
	media         mediaService
	places        placeReader
	moderators    announcer
	limiter       limiter
	translator    translator
	rewards       rewardService
	push          notifier
	jobs          *jobs.Runner
}

func New(pool *pgxpool.Pool, mediaModule mediaService, places placeReader, moderators announcer, translator translator, rewardsModule rewardService, pushModule notifier, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:            db,
		dorms:         newDormRepository(db),
		reviews:       newReviewRepository(db),
		photos:        newPhotoRepository(db),
		googleReviews: newGoogleReviewRepository(db),
		translations:  newTranslationRepository(db),
		media:         mediaModule,
		places:        places,
		moderators:    moderators,
		limiter:       ratelimit.New(pool, "housing-create", createLimit, createWindow),
		translator:    translator,
		rewards:       rewardsModule,
		push:          pushModule,
		jobs:          runner,
	}

	if err := jobs.Register(runner, m.announcePhotos, jobs.Options{Timeout: announcePhotosTimeout, MaxAttempts: announcePhotosAttempts}); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	if err := jobs.Register(runner, m.importGooglePlace, jobs.Options{Timeout: importGoogleTimeout, MaxAttempts: importGoogleAttempts}); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	if err := jobs.Register(runner, m.translateDormReview, jobs.Options{Timeout: translateTimeout, MaxAttempts: translateMaxAttempts}); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	if err := jobs.Register(runner, m.translatePending, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	if err := jobs.Schedule(runner, "housing-translate-pending", TranslatePendingArgs{}, translatePendingEvery); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	if err := jobs.Register(runner, m.announceNewReviews, jobs.Options{Timeout: newReviewsTimeout, MaxAttempts: newReviewsAttempts}); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	if err := jobs.Schedule(runner, "housing-new-reviews", NewReviewsArgs{}, newReviewsEvery); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	dorms := &dormHandler{housing: m}
	reviews := &reviewHandler{housing: m}
	photos := &photoHandler{housing: m}
	googleReviews := &googleReviewHandler{housing: m}

	huma.Register(api, listDormsOperation, dorms.listDorms)
	huma.Register(api, getDormOperation, dorms.getDorm)
	huma.Register(api, createDormOperation, dorms.createDorm)
	huma.Register(api, replaceDormOperation, dorms.replaceDorm)
	huma.Register(api, importDormFromGoogleOperation, dorms.importDormFromGoogle)
	huma.Register(api, reviewDormOperation, reviews.reviewDorm)
	huma.Register(api, listDormReviewsOperation, reviews.listDormReviews)
	huma.Register(api, deleteMyDormReviewOperation, reviews.deleteMyDormReview)
	huma.Register(api, listDormPhotosOperation, photos.listDormPhotos)
	huma.Register(api, addDormPhotoOperation, photos.addDormPhoto)
	huma.Register(api, proposeDormPhotoOperation, photos.proposeDormPhoto)
	huma.Register(api, listPendingDormPhotosOperation, photos.listPendingDormPhotos)
	huma.Register(api, approveDormPhotoOperation, photos.approveDormPhoto)
	huma.Register(api, setDormPhotoCoverOperation, photos.setDormPhotoCover)
	huma.Register(api, unsetDormPhotoCoverOperation, photos.unsetDormPhotoCover)
	huma.Register(api, deleteDormPhotoOperation, photos.deleteDormPhoto)
	huma.Register(api, listDormGoogleReviewsOperation, googleReviews.listDormGoogleReviews)
	huma.Register(api, deleteGoogleReviewOperation, googleReviews.deleteGoogleReview)
}
