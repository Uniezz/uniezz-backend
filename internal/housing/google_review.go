package housing

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
)

type googleReviewQuery struct {
	DormID uuid.UUID
	Cursor string
	Limit  int
}

func (m Module) listGoogleReviews(ctx context.Context, q googleReviewQuery) ([]GoogleReview, *string, error) {
	after, err := decodePageCursor(q.Cursor)
	if err != nil {
		return nil, nil, err
	}
	if _, err := m.dorms.get(ctx, nil, q.DormID); err != nil {
		return nil, nil, err
	}
	rows, err := m.googleReviews.list(ctx, googleReviewFilter{DormID: q.DormID, After: after, Limit: q.Limit + 1})
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last googleReviewRow) any {
		return pageCursor{CreatedAt: last.PublishedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	reviews := make([]GoogleReview, 0, len(rows))
	for _, row := range rows {
		reviews = append(reviews, GoogleReview(row))
	}
	return reviews, next, nil
}

func (m Module) deleteGoogleReview(ctx context.Context, id uuid.UUID) error {
	return m.googleReviews.hide(ctx, id)
}
