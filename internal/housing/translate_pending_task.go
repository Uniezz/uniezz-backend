package housing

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

func (TranslatePendingArgs) Kind() string { return "housing.translate-pending.v1" }

func (m Module) translatePending(ctx context.Context, _ TranslatePendingArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	ids, err := m.translations.untranslatedReviews(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := m.jobs.Enqueue(ctx, TranslateDormReviewArgs{ReviewID: id}); err != nil {
			return err
		}
	}
	return nil
}
