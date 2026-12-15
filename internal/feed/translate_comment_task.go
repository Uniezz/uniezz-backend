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
	if !translate.Translatable(source) {
		return m.translations.markComment(ctx, args.CommentID, source, nil)
	}
	done, err := m.translations.commentLanguages(ctx, args.CommentID)
	if err != nil {
		return err
	}

	lang, _ := translate.Detect(source)
	for _, target := range translate.Targets {
		if lang == string(target) || done[string(target)] {
			continue
		}
		out, detected, err := m.translator.Translate(ctx, []string{source}, lang, target)
		if err != nil {
			return translateError(err)
		}
		lang = detected
		if lang == string(target) {
			continue
		}
		stored, err := m.translations.saveComment(ctx, args.CommentID, source, string(target), out[0])
		if err != nil || !stored {
			return err
		}
	}
	return m.translations.markComment(ctx, args.CommentID, source, languageOrNil(lang))
}
