package feed

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

func (m Module) readingLanguage(ctx context.Context, viewerID uuid.UUID) (translate.Language, error) {
	if viewerID == uuid.Nil {
		return translate.Polish, nil
	}
	lang, translateContent, err := m.translations.readingSettings(ctx, viewerID)
	if err != nil {
		return "", err
	}
	return translate.ReadingLanguage(lang, translateContent), nil
}
