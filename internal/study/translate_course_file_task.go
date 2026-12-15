package study

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

type TranslateCourseFileArgs struct {
	FileID uuid.UUID `json:"fileId"`
}

func (TranslateCourseFileArgs) Kind() string { return "study.translate-course-file.v1" }

func (m Module) translateCourseFile(ctx context.Context, args TranslateCourseFileArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	source, err := m.translations.fileSource(ctx, args.FileID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	done, err := m.translations.fileLanguages(ctx, args.FileID)
	if err != nil {
		return err
	}

	res, runErr := translate.Run(ctx, m.translator, []string{source}, done)
	for target, out := range res.Translations {
		stored, err := m.translations.saveFile(ctx, args.FileID, source, string(target), out[0])
		if err != nil || !stored {
			return err
		}
	}
	if runErr != nil {
		return translateError(runErr)
	}
	return m.translations.markFile(ctx, args.FileID, source, translate.LanguageOrNil(res.Language))
}
