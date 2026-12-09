// Package housing owns the dorm catalogue: dorms that moderators describe,
// with prices, photos and nearby universities, and the reviews students write
// about them.
package housing

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/telegram"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	createLimit  = 20
	createWindow = time.Hour
)

var (
	_ mediaService = media.Module{}
	_ announcer    = telegram.Thread{}
	_ limiter      = (*ratelimit.Limiter)(nil)
)

type mediaService interface {
	CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkDeleting(ctx context.Context, mediaID uuid.UUID) error
	Delete(ctx context.Context, mediaID uuid.UUID) error
	URLOf(ctx context.Context, ref media.Ref) (string, error)
	URLOrNil(ctx context.Context, ref *media.Ref) *string
}

type announcer interface {
	Send(ctx context.Context, text string) error
}

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx         database.Transactor
	dorms      *dormRepository
	reviews    *reviewRepository
	photos     *photoRepository
	media      mediaService
	moderators announcer
	limiter    limiter
	jobs       *jobs.Runner
}

func New(pool *pgxpool.Pool, mediaModule mediaService, moderators announcer, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:         db,
		dorms:      newDormRepository(db),
		reviews:    newReviewRepository(db),
		photos:     newPhotoRepository(db),
		media:      mediaModule,
		moderators: moderators,
		limiter:    ratelimit.New(pool, "housing-create", createLimit, createWindow),
		jobs:       runner,
	}

	if err := jobs.Register(runner, m.announcePhotos, jobs.Options{Timeout: announcePhotosTimeout, MaxAttempts: announcePhotosAttempts}); err != nil {
		return Module{}, fmt.Errorf("housing: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	dorms := &dormHandler{housing: m}
	reviews := &reviewHandler{housing: m}
	photos := &photoHandler{housing: m}

	huma.Register(api, listDormsOperation, dorms.listDorms)
	huma.Register(api, getDormOperation, dorms.getDorm)
	huma.Register(api, createDormOperation, dorms.createDorm)
	huma.Register(api, replaceDormOperation, dorms.replaceDorm)
	huma.Register(api, reviewDormOperation, reviews.reviewDorm)
	huma.Register(api, listDormReviewsOperation, reviews.listDormReviews)
	huma.Register(api, deleteMyDormReviewOperation, reviews.deleteMyDormReview)
	huma.Register(api, listDormPhotosOperation, photos.listDormPhotos)
	huma.Register(api, addDormPhotoOperation, photos.addDormPhoto)
	huma.Register(api, proposeDormPhotoOperation, photos.proposeDormPhoto)
	huma.Register(api, listPendingDormPhotosOperation, photos.listPendingDormPhotos)
	huma.Register(api, approveDormPhotoOperation, photos.approveDormPhoto)
	huma.Register(api, deleteDormPhotoOperation, photos.deleteDormPhoto)
}
