package profile

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

func (m Module) readingLanguage(ctx context.Context, viewerID uuid.UUID) (translate.Language, error) {
	lang, err := m.translations.userLanguage(ctx, viewerID)
	if err != nil {
		return "", err
	}
	return translate.ReadingLanguage(lang), nil
}
