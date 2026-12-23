package meetups

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/text"
)

const (
	maxGoalLength  = 100
	maxPlaceLength = 100
)

func cleanGoal(s string) (string, error) {
	return cleanLine("goal", s, maxGoalLength)
}

func cleanPlace(s string) (string, error) {
	return cleanLine("place", s, maxPlaceLength)
}

func cleanLine(field, s string, maxLength int) (string, error) {
	clean := strings.Join(strings.Fields(text.Plain(s, false)), " ")
	if n := utf8.RuneCountInString(clean); n == 0 || n > maxLength {
		return "", ErrInvalidInput
	}
	if err := text.Allowed(field, clean); err != nil {
		return "", fmt.Errorf("%w: %w", ErrContentNotAllowed, err)
	}
	return clean, nil
}
