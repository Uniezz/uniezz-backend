package moderation

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/google/uuid"
)

func (m Module) banUser(ctx context.Context, actorID, userID uuid.UUID, d decision) error {
	d, err := d.clean()
	if err != nil {
		return err
	}
	bannedAt, err := m.staff.BannedAt(ctx, userID)
	if errors.Is(err, auth.ErrUserNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	err = m.staff.Ban(ctx, userID)
	if errors.Is(err, auth.ErrUserNotFound) {
		return ErrNotFound
	}
	if errors.Is(err, auth.ErrStaff) {
		return ErrTargetIsStaff
	}
	if err != nil {
		return err
	}
	if err := m.queue.resolveUser(ctx, userID, ReportReviewed); err != nil {
		return err
	}
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.actions.createDecision(ctx, actorID, ActionBan, userID, d); err != nil {
			return err
		}
		if bannedAt != nil {
			return nil
		}
		// No push: a banned student has no active session to receive it.
		return m.runner.Enqueue(ctx, SendStatementArgs{UserID: userID, Action: ActionBan, Reason: d.Reason, Note: d.Note})
	})
	if err == nil && bannedAt == nil {
		m.runner.Wake()
	}
	return err
}

func (m Module) unbanUser(ctx context.Context, actorID, userID uuid.UUID) error {
	bannedAt, err := m.staff.BannedAt(ctx, userID)
	if err != nil && !errors.Is(err, auth.ErrUserNotFound) {
		return err
	}
	if err := m.staff.Unban(ctx, userID); err != nil {
		return err
	}
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.actions.create(ctx, actorID, ActionUnban, userID); err != nil {
			return err
		}
		if bannedAt == nil {
			return nil
		}
		return m.queueStatement(ctx, SendStatementArgs{UserID: userID, Action: ActionUnban})
	})
	if err == nil && bannedAt != nil {
		m.runner.Wake()
		m.push.Wake()
	}
	return err
}

func (m Module) ban(ctx context.Context, userID uuid.UUID) (*Ban, error) {
	at, err := m.staff.BannedAt(ctx, userID)
	if errors.Is(err, auth.ErrUserNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &Ban{UserID: userID, BannedAt: at}, nil
}
