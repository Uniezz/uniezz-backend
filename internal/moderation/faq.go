package moderation

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/faq"
	"github.com/google/uuid"
)

func (m Module) rejectFaqProposal(ctx context.Context, actorID, entryID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		err := m.faq.RejectProposal(ctx, entryID)
		if errors.Is(err, faq.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return m.actions.create(ctx, actorID, ActionRejectFaqProposal, entryID)
	})
}

func (m Module) removeFaqEntry(ctx context.Context, actorID, entryID uuid.UUID, d decision) error {
	d, err := d.clean()
	if err != nil {
		return err
	}
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		authorID, err := m.faq.RemoveEntry(ctx, entryID)
		if err != nil {
			return err
		}
		if err := m.actions.createDecision(ctx, actorID, ActionRemoveFaqEntry, entryID, d); err != nil {
			return err
		}
		if authorID == uuid.Nil {
			return nil
		}
		return m.queueStatement(ctx, SendStatementArgs{UserID: authorID, Action: ActionRemoveFaqEntry, Reason: d.Reason, Note: d.Note})
	})
}
