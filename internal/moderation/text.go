package moderation

import (
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/text"
)

const maxNoteLength = 500

func cleanNote(s string) (string, error) {
	note := text.Plain(s, true)
	if utf8.RuneCountInString(note) > maxNoteLength {
		return "", ErrInvalidInput
	}
	return note, nil
}
