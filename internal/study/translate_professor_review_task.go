package study

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

type TranslateProfessorReviewArgs struct {
	ReviewID uuid.UUID `json:"reviewId"`
}

func (TranslateProfessorReviewArgs) Kind() string { return "study.translate-professor-review.v1" }

func (m Module) translateProfessorReview(ctx context.Context, args TranslateProfessorReviewArgs) error {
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
		return translateError(runErr)
	}
	return m.translations.markReview(ctx, args.ReviewID, source, translate.LanguageOrNil(res.Language))
}
