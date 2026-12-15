package housing

import (
	"context"
	"errors"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

const (
	translateTimeout     = 2 * time.Minute
	translateMaxAttempts = 5
)

type TranslateDormReviewArgs struct {
	ReviewID uuid.UUID `json:"reviewId"`
}

func (TranslateDormReviewArgs) Kind() string { return "housing.translate-dorm-review.v1" }

func (m Module) translateDormReview(ctx context.Context, args TranslateDormReviewArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	source, err := m.translations.reviewSource(ctx, args.ReviewID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	done, err := m.translations.reviewLanguages(ctx, args.ReviewID)
	if err != nil {
		return err
	}

	res, runErr := translate.Run(ctx, m.translator, []string{source}, done)
	for target, out := range res.Translations {
		stored, err := m.translations.saveReview(ctx, args.ReviewID, source, string(target), out[0])
		if err != nil || !stored {
			return err
		}
	}
	if runErr != nil {
		if errors.Is(runErr, translate.ErrRejected) {
			return jobs.Permanent(runErr)
		}
		return runErr
	}
	return m.translations.markReview(ctx, args.ReviewID, source, translate.LanguageOrNil(res.Language))
}
