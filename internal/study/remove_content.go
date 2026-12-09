package study

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

func (m Module) RemoveContent(ctx context.Context, targetType string, id uuid.UUID) (uuid.UUID, error) {
	authorID, _, err := m.ReportTarget(ctx, uuid.Nil, targetType, id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return uuid.Nil, err
	}
	switch reportTarget(targetType) {
	case reportTargetFile:
		return authorID, m.deleteFile(ctx, uuid.Nil, id, true)
	case reportTargetCourse:
		return authorID, m.deleteCourse(ctx, uuid.Nil, id, true)
	case reportTargetCourseComment:
		return authorID, m.comments.remove(ctx, id)
	case reportTargetProfessorReview:
		return authorID, m.reviews.remove(ctx, id)
	}
	return uuid.Nil, ErrNotFound
}
