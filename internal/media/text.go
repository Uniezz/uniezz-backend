package media

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/text"
)

const maxFileNameLength = 255

func cleanFileName(name *string) (*string, error) {
	if name == nil {
		return nil, nil
	}
	clean := text.Plain(*name, false)
	if i := strings.LastIndexAny(clean, `/\`); i >= 0 {
		clean = strings.TrimSpace(clean[i+1:])
	}
	if clean == "" || utf8.RuneCountInString(clean) > maxFileNameLength {
		return nil, fmt.Errorf("%w: file name must be 1 to %d characters", ErrInvalidUpload, maxFileNameLength)
	}
	return &clean, nil
}
