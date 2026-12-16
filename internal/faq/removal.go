package faq

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

func (m Module) RejectProposal(ctx context.Context, id uuid.UUID) error {
	return m.entries.reject(ctx, id)
}

// RemoveEntry returns the author of the removed entry, or uuid.Nil when it was already gone.
func (m Module) RemoveEntry(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	authorID, err := m.entries.delete(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, nil
	}
	return authorID, err
}
