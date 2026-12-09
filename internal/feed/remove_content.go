package feed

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
	switch targetType {
	case TargetPost:
		return authorID, ignoreGone(m.removePost(ctx, id, nil))
	case TargetComment:
		return authorID, ignoreGone(m.removeComment(ctx, id, nil))
	}
	return uuid.Nil, ErrNotFound
}
