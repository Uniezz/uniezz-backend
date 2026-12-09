package housing

import (
	"context"

	"github.com/google/uuid"
)

const reportTargetDormReview = "dorm_review"

// ReportTarget returns the author of a reported dorm review and a copy of
// what was reported, kept with the report.
func (m Module) ReportTarget(ctx context.Context, _ uuid.UUID, targetType string, id uuid.UUID) (uuid.UUID, map[string]any, error) {
	if targetType != reportTargetDormReview {
		return uuid.Nil, nil, ErrNotFound
	}
	row, err := m.reviews.get(ctx, id)
	if err != nil {
		return uuid.Nil, nil, err
	}
	return row.AuthorID, map[string]any{"content": row.Content, "rating": row.Rating, "dormId": row.DormID}, nil
}
