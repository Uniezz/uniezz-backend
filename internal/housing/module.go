// Package housing owns the dorm catalogue: dorms that moderators describe,
// with prices, photos and nearby universities, and the reviews students write
// about them.
package housing

import (
	"context"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	createLimit  = 20
	createWindow = time.Hour
)

var _ limiter = (*ratelimit.Limiter)(nil)

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx      database.Transactor
	dorms   *dormRepository
	reviews *reviewRepository
	limiter limiter
}

func New(pool *pgxpool.Pool) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:      db,
		dorms:   newDormRepository(db),
		reviews: newReviewRepository(db),
		limiter: ratelimit.New(pool, "housing-create", createLimit, createWindow),
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	dorms := &dormHandler{housing: m}
	reviews := &reviewHandler{housing: m}

	huma.Register(api, listDormsOperation, dorms.listDorms)
	huma.Register(api, getDormOperation, dorms.getDorm)
	huma.Register(api, createDormOperation, dorms.createDorm)
	huma.Register(api, replaceDormOperation, dorms.replaceDorm)
	huma.Register(api, reviewDormOperation, reviews.reviewDorm)
	huma.Register(api, listDormReviewsOperation, reviews.listDormReviews)
	huma.Register(api, deleteMyDormReviewOperation, reviews.deleteMyDormReview)
}
