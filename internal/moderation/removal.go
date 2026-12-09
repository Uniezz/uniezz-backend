package moderation

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

func (m Module) removeContent(ctx context.Context, actorID uuid.UUID, targetType string, id uuid.UUID, d decision) error {
	d, err := d.clean()
	if err != nil {
		return err
	}

	t, ok := m.targets[targetType]
	remover, removable := t.owner.(removableContent)
	if !ok || !removable || t.action == "" {
		return ErrInvalidInput
	}
	action := t.action
	authorID, err := remover.RemoveContent(ctx, targetType, id)
	if errors.Is(err, t.notFound) {
		authorID, err = uuid.Nil, nil
	}
	if err != nil {
		return err
	}
	if err := m.queue.resolveTarget(ctx, targetType, id, ReportReviewed); err != nil {
		return err
	}
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.actions.createDecision(ctx, actorID, action, id, d); err != nil {
			return err
		}
		if authorID == uuid.Nil {
			return nil
		}
		return m.queueStatement(ctx, SendStatementArgs{UserID: authorID, Action: action, Reason: d.Reason, Note: d.Note})
	})
	if err == nil && authorID != uuid.Nil {
		m.runner.Wake()
		m.push.Wake()
	}
	return err
}
