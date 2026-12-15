package profile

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

type TranslateBioArgs struct {
	UserID uuid.UUID `json:"userId"`
}

func (TranslateBioArgs) Kind() string { return "profile.translate-bio.v1" }

func (m Module) translateBio(ctx context.Context, args TranslateBioArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	source, err := m.translations.bioSource(ctx, args.UserID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil || source == "" {
		return err
	}
	done, err := m.translations.bioLanguages(ctx, args.UserID)
	if err != nil {
		return err
	}

	res, runErr := translate.Run(ctx, m.translator, []string{source}, done)
	for target, out := range res.Translations {
		stored, err := m.translations.saveBio(ctx, args.UserID, source, string(target), out[0])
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
	return m.translations.markBio(ctx, args.UserID, source, translate.LanguageOrNil(res.Language))
}
