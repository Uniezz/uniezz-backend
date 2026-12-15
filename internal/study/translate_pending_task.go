package study

import (
	"context"
	"time"
)

const (
	translatePendingSchedule = "study-translate-pending"
	translatePendingEvery    = time.Hour
	translatePendingBatch    = 100
	translatePendingGrace    = 10 * time.Minute
)

type TranslatePendingArgs struct{}

func (TranslatePendingArgs) Kind() string { return "study.translate-pending.v1" }

func (m Module) translatePending(ctx context.Context, _ TranslatePendingArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	courseIDs, err := m.translations.untranslatedCourses(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range courseIDs {
		if err := m.jobs.Enqueue(ctx, TranslateCourseArgs{CourseID: id}); err != nil {
			return err
		}
	}
	fileIDs, err := m.translations.untranslatedFiles(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range fileIDs {
		if err := m.jobs.Enqueue(ctx, TranslateCourseFileArgs{FileID: id}); err != nil {
			return err
		}
	}
	commentIDs, err := m.translations.untranslatedComments(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range commentIDs {
		if err := m.jobs.Enqueue(ctx, TranslateCourseCommentArgs{CommentID: id}); err != nil {
			return err
		}
	}
	reviewIDs, err := m.translations.untranslatedReviews(ctx, translatePendingGrace, translatePendingBatch)
	if err != nil {
		return err
	}
	for _, id := range reviewIDs {
		if err := m.jobs.Enqueue(ctx, TranslateProfessorReviewArgs{ReviewID: id}); err != nil {
			return err
		}
	}
	return nil
}
