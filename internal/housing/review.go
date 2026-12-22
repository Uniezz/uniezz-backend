package housing

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

type reviewChange struct {
	DormID  uuid.UUID
	Rating  int
	Content string
}

type reviewQuery struct {
	ViewerID *uuid.UUID
	DormID   uuid.UUID
	Cursor   string
	Limit    int
}

func (q reviewQuery) filter() (reviewFilter, error) {
	after, err := decodePageCursor(q.Cursor)
	if err != nil {
		return reviewFilter{}, err
	}
	return reviewFilter{ViewerID: q.ViewerID, DormID: q.DormID, After: after, Limit: q.Limit + 1}, nil
}

func (m Module) reviewDorm(ctx context.Context, userID uuid.UUID, change reviewChange) (*DormReview, error) {
	if change.Rating < minRating || change.Rating > maxRating {
		return nil, ErrInvalidInput
	}
	content, err := cleanReview(change.Content)
	if err != nil {
		return nil, err
	}

	var row *reviewRow
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.allowCreate(ctx, userID); err != nil {
			return err
		}
		if err := m.dorms.lock(ctx, change.DormID); err != nil {
			return err
		}
		old, found, err := m.reviews.getRating(ctx, change.DormID, userID)
		if err != nil {
			return err
		}
		changed, err := m.translations.resetReview(ctx, change.DormID, userID, content)
		if err != nil {
			return err
		}
		if row, err = m.reviews.save(ctx, change.DormID, userID, change.Rating, content); err != nil {
			return err
		}
		if found {
			if err := m.dorms.addToRating(ctx, change.DormID, 0, change.Rating-old); err != nil {
				return err
			}
		} else {
			if err := m.dorms.addToRating(ctx, change.DormID, 1, change.Rating); err != nil {
				return err
			}
			if _, err := m.rewards.Grant(ctx, userID, rewards.ReasonDormReviewed, &change.DormID, nil); err != nil {
				return err
			}
		}
		if found && !changed {
			return nil
		}
		return m.jobs.Enqueue(ctx, TranslateDormReviewArgs{ReviewID: row.ID})
	})
	if err != nil {
		return nil, err
	}
	review := toReview(*row, &userID)
	return &review, nil
}

func (m Module) listReviews(ctx context.Context, q reviewQuery) ([]DormReview, *string, error) {
	filter, err := q.filter()
	if err != nil {
		return nil, nil, err
	}
	if _, err := m.dorms.get(ctx, q.ViewerID, q.DormID); err != nil {
		return nil, nil, err
	}
	if filter.Language, err = m.readingLanguage(ctx, q.ViewerID); err != nil {
		return nil, nil, err
	}
	rows, err := m.reviews.list(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last reviewRow) any {
		return pageCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	reviews := make([]DormReview, 0, len(rows))
	for _, row := range rows {
		reviews = append(reviews, toReview(row, q.ViewerID))
	}
	return reviews, next, nil
}

func (m Module) deleteReview(ctx context.Context, userID, dormID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.dorms.lock(ctx, dormID); errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		rating, found, err := m.reviews.delete(ctx, dormID, userID)
		if err != nil || !found {
			return err
		}
		return m.dorms.addToRating(ctx, dormID, -1, -rating)
	})
}

func (m Module) removeReview(ctx context.Context, id uuid.UUID) error {
	row, err := m.reviews.get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.dorms.lock(ctx, row.DormID); errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		rating, found, err := m.reviews.deleteByID(ctx, id)
		if err != nil || !found {
			return err
		}
		return m.dorms.addToRating(ctx, row.DormID, -1, -rating)
	})
}

func toReview(row reviewRow, viewerID *uuid.UUID) DormReview {
	return DormReview{
		ID:        row.ID,
		DormID:    row.DormID,
		Rating:    row.Rating,
		Content:   row.Content,
		IsMine:    viewerID != nil && row.AuthorID == *viewerID,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
