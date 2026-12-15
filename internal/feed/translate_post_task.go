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
	done, err := m.translations.postLanguages(ctx, args.PostID)
	if err != nil {
		return err
	}

	res, runErr := translate.Run(ctx, m.translator, []string{source.Title, source.Content}, done)
	for target, out := range res.Translations {
		stored, err := m.translations.savePost(ctx, args.PostID, source, string(target), postText{Title: out[0], Content: out[1]})
		if err != nil || !stored {
			return err
		}
	}
	if runErr != nil {
		return translateError(runErr)
	}
	return m.translations.markPost(ctx, args.PostID, source, translate.LanguageOrNil(res.Language))
}

func translateError(err error) error {
	if errors.Is(err, translate.ErrRejected) {
		return jobs.Permanent(err)
	}
	return err
}
