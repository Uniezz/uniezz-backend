package housing

import (
	"context"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type dormChange struct {
	Name            string
	Address         *string
	Latitude        *float64
	Longitude       *float64
	Description     *string
	PriceMin        *int
	PriceMax        *int
	PricesCheckedOn *string
	UniversityIDs   []string
	GoogleMapsURL   *string
}

func (c dormChange) fields() (dormFields, error) {
	name, err := cleanName(c.Name)
	if err != nil {
		return dormFields{}, err
	}
	address, err := cleanAddress(c.Address)
	if err != nil {
		return dormFields{}, err
	}
	description, err := cleanDescription(c.Description)
	if err != nil {
		return dormFields{}, err
	}
	mapsURL, err := cleanMapsURL(c.GoogleMapsURL)
	if err != nil {
		return dormFields{}, err
	}
	universities, err := cleanUniversityIDs(c.UniversityIDs)
	if err != nil {
		return dormFields{}, err
	}
	f := dormFields{
		Name:          name,
		Address:       address,
		Description:   description,
		GoogleMapsURL: mapsURL,
		UniversityIDs: universities,
	}
	switch {
	case c.Latitude == nil && c.Longitude == nil:
	case c.Latitude == nil || c.Longitude == nil:
		return dormFields{}, ErrInvalidInput
	case *c.Latitude < -90 || *c.Latitude > 90 || *c.Longitude < -180 || *c.Longitude > 180:
		return dormFields{}, ErrInvalidInput
	default:
		f.Latitude, f.Longitude = c.Latitude, c.Longitude
	}
	switch {
	case c.PriceMin == nil && c.PriceMax == nil && c.PricesCheckedOn == nil:
	case c.PriceMin == nil || c.PriceMax == nil || c.PricesCheckedOn == nil:
		return dormFields{}, ErrInvalidInput
	case *c.PriceMin < 0 || *c.PriceMax < *c.PriceMin || *c.PriceMax > maxPricePLN:
		return dormFields{}, ErrInvalidInput
	default:
		checkedOn, err := time.Parse(dateLayout, *c.PricesCheckedOn)
		if err != nil {
			return dormFields{}, ErrInvalidInput
		}
		f.PriceMin, f.PriceMax, f.PricesCheckedOn = c.PriceMin, c.PriceMax, &checkedOn
	}
	return f, nil
}

type dormQuery struct {
	ViewerID     *uuid.UUID
	UniversityID string
	Cursor       string
	Limit        int
}

func (q dormQuery) filter() (dormFilter, error) {
	after, err := decodeNameCursor(q.Cursor)
	if err != nil {
		return dormFilter{}, err
	}
	return dormFilter{ViewerID: q.ViewerID, UniversityID: q.UniversityID, After: after, Limit: q.Limit + 1}, nil
}

func (m Module) listDorms(ctx context.Context, q dormQuery) ([]Dorm, *string, error) {
	filter, err := q.filter()
	if err != nil {
		return nil, nil, err
	}
	rows, err := m.dorms.list(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last dormRow) any {
		return nameCursor{Name: last.Name, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	dorms := make([]Dorm, 0, len(rows))
	for _, row := range rows {
		dorms = append(dorms, m.toDorm(ctx, row))
	}
	return dorms, next, nil
}

func (m Module) getDorm(ctx context.Context, viewerID *uuid.UUID, id uuid.UUID) (*Dorm, error) {
	row, err := m.dorms.get(ctx, viewerID, id)
	if err != nil {
		return nil, err
	}
	dorm := m.toDorm(ctx, *row)
	return &dorm, nil
}

func (m Module) createDorm(ctx context.Context, userID uuid.UUID, change dormChange) (*Dorm, error) {
	fields, err := change.fields()
	if err != nil {
		return nil, err
	}

	var id uuid.UUID
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.checkUniversities(ctx, fields.UniversityIDs); err != nil {
			return err
		}
		if id, err = m.dorms.create(ctx, fields); err != nil {
			return err
		}
		if err := m.dorms.replaceUniversities(ctx, id, fields.UniversityIDs); err != nil {
			return err
		}
		if fields.GoogleMapsURL == nil {
			return nil
		}
		return m.jobs.Enqueue(ctx, ImportGooglePlaceArgs{DormID: id, ActorID: userID})
	})
	if err != nil {
		return nil, err
	}
	return m.getDorm(ctx, &userID, id)
}

func (m Module) replaceDorm(ctx context.Context, userID, id uuid.UUID, change dormChange) (*Dorm, error) {
	fields, err := change.fields()
	if err != nil {
		return nil, err
	}

	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.checkUniversities(ctx, fields.UniversityIDs); err != nil {
			return err
		}
		linkChanged, err := m.dorms.replace(ctx, id, fields)
		if err != nil {
			return err
		}
		if err := m.dorms.replaceUniversities(ctx, id, fields.UniversityIDs); err != nil {
			return err
		}
		if !linkChanged {
			return nil
		}
		if err := m.googleReviews.deleteByDorm(ctx, id); err != nil {
			return err
		}
		if fields.GoogleMapsURL == nil {
			return nil
		}
		return m.jobs.Enqueue(ctx, ImportGooglePlaceArgs{DormID: id, ActorID: userID})
	})
	if err != nil {
		return nil, err
	}
	return m.getDorm(ctx, &userID, id)
}

func (m Module) importFromGoogle(ctx context.Context, userID, id uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		row, err := m.dorms.get(ctx, nil, id)
		if err != nil {
			return err
		}
		if row.GoogleMapsURL == nil {
			return ErrNoMapsURL
		}
		return m.jobs.Enqueue(ctx, ImportGooglePlaceArgs{DormID: id, ActorID: userID})
	})
}

func (m Module) checkUniversities(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	n, err := m.dorms.countSupportedUniversities(ctx, ids)
	if err != nil {
		return err
	}
	if n != len(ids) {
		return ErrUnknownUniversity
	}
	return nil
}

func (m Module) toDorm(ctx context.Context, row dormRow) Dorm {
	dorm := Dorm{
		ID:                row.ID,
		Name:              row.Name,
		Address:           row.Address,
		Latitude:          row.Latitude,
		Longitude:         row.Longitude,
		Description:       row.Description,
		PriceMin:          row.PriceMin,
		PriceMax:          row.PriceMax,
		UniversityIDs:     row.UniversityIDs,
		GoogleMapsURL:     row.GoogleMapsURL,
		GoogleRating:      row.GoogleRating,
		GoogleReviewCount: row.GoogleReviewCount,
		RatingAverage:     ratingAverage(row.RatingSum, row.RatingCount),
		RatingCount:       row.RatingCount,
		MyRating:          row.MyRating,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
		CoverURL:          m.media.URLOrNil(ctx, media.RefOf(row.CoverKind, row.CoverObjectKey)),
	}
	if dorm.UniversityIDs == nil {
		dorm.UniversityIDs = []string{}
	}
	if row.PricesCheckedOn != nil {
		checkedOn := row.PricesCheckedOn.Format(dateLayout)
		dorm.PricesCheckedOn = &checkedOn
	}
	return dorm
}

func ratingAverage(sum, count int) float64 {
	if count == 0 {
		return 0
	}
	return float64(sum) / float64(count)
}
