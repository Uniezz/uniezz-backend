// Package housing owns the dorm catalogue: dorms that moderators describe,
// with prices, photos and nearby universities, and the reviews students write
// about them.
package housing

import (
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	tx    database.Transactor
	dorms *dormRepository
}

func New(pool *pgxpool.Pool) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:    db,
		dorms: newDormRepository(db),
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	dorms := &dormHandler{housing: m}

	huma.Register(api, listDormsOperation, dorms.listDorms)
	huma.Register(api, getDormOperation, dorms.getDorm)
	huma.Register(api, createDormOperation, dorms.createDorm)
	huma.Register(api, replaceDormOperation, dorms.replaceDorm)
}
