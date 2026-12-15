package feed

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

type TranslatePostArgs struct {
	PostID uuid.UUID `json:"postId"`
}

func (TranslatePostArgs) Kind() string { return "feed.translate-post.v1" }

func (m Module) translatePost(ctx context.Context, args TranslatePostArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	source, err := m.translations.postSource(ctx, args.PostID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	whole := source.Title + "\n\n" + source.Content
	if !translate.Translatable(whole) {
		return m.translations.markPost(ctx, args.PostID, source, nil)
	}
	done, err := m.translations.postLanguages(ctx, args.PostID)
	if err != nil {
		return err
	}

	lang, _ := translate.Detect(whole)
	for _, target := range translate.Targets {
		if lang == string(target) || done[string(target)] {
			continue
		}
		out, detected, err := m.translator.Translate(ctx, []string{source.Title, source.Content}, lang, target)
		if err != nil {
			return translateError(err)
		}
		lang = detected
		if lang == string(target) {
			continue
		}
		stored, err := m.translations.savePost(ctx, args.PostID, source, string(target), postText{Title: out[0], Content: out[1]})
		if err != nil || !stored {
			return err
		}
	}
	return m.translations.markPost(ctx, args.PostID, source, languageOrNil(lang))
}

func translateError(err error) error {
	if errors.Is(err, translate.ErrRejected) {
		return jobs.Permanent(err)
	}
	return err
}

func languageOrNil(lang string) *string {
	if lang == "" {
		return nil
	}
	return &lang
}
