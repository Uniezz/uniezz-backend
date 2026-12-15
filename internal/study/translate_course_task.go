package study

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

type TranslateCourseArgs struct {
	CourseID uuid.UUID `json:"courseId"`
}

func (TranslateCourseArgs) Kind() string { return "study.translate-course.v1" }

func (m Module) translateCourse(ctx context.Context, args TranslateCourseArgs) error {
	if !m.translator.Enabled() {
		return nil
	}
	source, err := m.translations.courseSource(ctx, args.CourseID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	done, err := m.translations.courseLanguages(ctx, args.CourseID)
	if err != nil {
		return err
	}

	res, runErr := translate.Run(ctx, m.translator, []string{source.Name, source.Description}, done)
	for target, out := range res.Translations {
		stored, err := m.translations.saveCourse(ctx, args.CourseID, source, string(target), courseText{Name: out[0], Description: out[1]})
		if err != nil || !stored {
			return err
		}
	}
	if runErr != nil {
		return translateError(runErr)
	}
	return m.translations.markCourse(ctx, args.CourseID, source, translate.LanguageOrNil(res.Language))
}

func translateError(err error) error {
	if errors.Is(err, translate.ErrRejected) {
		return jobs.Permanent(err)
	}
	return err
}
