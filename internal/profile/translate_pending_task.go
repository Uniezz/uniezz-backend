package profile

import (
	"context"
	"time"
)

const (
	translatePendingEvery = time.Hour
	translatePendingBatch = 100
	translatePendingGrace = 10 * time.Minute
)

type TranslatePendingArgs struct{}

func (TranslatePendingArgs) Kind() string { return "profile.translate-pending.v1" }

func (m Module) translatePending(ctx context.Context, _ TranslatePendingArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	userIDs, err := m.translations.untranslatedBios(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range userIDs {
		if err := m.jobs.Enqueue(ctx, TranslateBioArgs{UserID: id}); err != nil {
			return err
		}
	}
	return nil
}
