package media

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) Copy(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind Kind) (uuid.UUID, error) {
	source, err := m.repo.getReady(ctx, mediaID)
	if err != nil {
		return uuid.Nil, err
	}
	if source.Kind != kind {
		return uuid.Nil, ErrNotFound
	}

	key := objectKey(kind, source.ContentType)
	item, err := m.repo.createPending(ctx, ownerUserID, kind, key, source.ContentType, source.SizeBytes, source.FileName)
	if err != nil {
		return uuid.Nil, err
	}
	if err := m.storage.copyObject(ctx, source.ObjectKey, key); err != nil {
		return uuid.Nil, err
	}
	return item.ID, nil
}
