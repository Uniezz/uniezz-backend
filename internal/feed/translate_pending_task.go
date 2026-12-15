package feed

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

func (TranslatePendingArgs) Kind() string { return "feed.translate-pending.v1" }

func (m Module) translatePending(ctx context.Context, _ TranslatePendingArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	postIDs, err := m.translations.untranslatedPosts(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range postIDs {
		if err := m.jobs.Enqueue(ctx, TranslatePostArgs{PostID: id}); err != nil {
			return err
		}
	}
	commentIDs, err := m.translations.untranslatedComments(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range commentIDs {
		if err := m.jobs.Enqueue(ctx, TranslateCommentArgs{CommentID: id}); err != nil {
			return err
		}
	}
	return nil
}
