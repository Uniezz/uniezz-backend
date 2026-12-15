package feed

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

type TranslateCommentArgs struct {
	CommentID uuid.UUID `json:"commentId"`
}

func (TranslateCommentArgs) Kind() string { return "feed.translate-comment.v1" }

func (m Module) translateComment(ctx context.Context, args TranslateCommentArgs) error {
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
