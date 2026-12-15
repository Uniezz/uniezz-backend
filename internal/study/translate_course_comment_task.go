package study

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

type TranslateCourseCommentArgs struct {
	CommentID uuid.UUID `json:"commentId"`
}

func (TranslateCourseCommentArgs) Kind() string { return "study.translate-course-comment.v1" }

func (m Module) translateCourseComment(ctx context.Context, args TranslateCourseCommentArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	source, err := m.translations.commentSource(ctx, args.CommentID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	done, err := m.translations.commentLanguages(ctx, args.CommentID)
	if err != nil {
		return err
	}

	res, runErr := translate.Run(ctx, m.translator, []string{source}, done)
	for target, out := range res.Translations {
		stored, err := m.translations.saveComment(ctx, args.CommentID, source, string(target), out[0])
		if err != nil || !stored {
			return err
		}
	}
	if runErr != nil {
		return translateError(runErr)
	}
	return m.translations.markComment(ctx, args.CommentID, source, translate.LanguageOrNil(res.Language))
}
