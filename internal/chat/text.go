package chat

import (
	"fmt"
	"regexp"
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/text"
)

const (
	maxBodyLength   = 4000
	maxAttachments  = 5
	minNameLength   = 1
	maxNameLength   = 80
	maxGroupMembers = 50

	maxDescriptionLength = 500

	maxLinkLength         = 2048
	maxPreviewTitle       = 200
	maxPreviewDescription = 300
	maxPreviewSiteName    = 100
)

func cleanBody(body string, attachments int) (string, error) {
	clean := text.Plain(body, true)
	length := utf8.RuneCountInString(clean)
	if length > maxBodyLength || (length == 0 && attachments == 0) {
		return "", ErrInvalidInput
	}
	return clean, nil
}

var linkPattern = regexp.MustCompile(`(?i)https?://|www\.|\b[a-z0-9-]+\.[a-z]{2,}\b`)

func hasLink(body string) bool {
	return linkPattern.MatchString(body)
}

func cleanName(name string) (string, error) {
	clean := text.Plain(name, false)
	length := utf8.RuneCountInString(clean)
	if length < minNameLength || length > maxNameLength {
		return "", ErrInvalidInput
	}
	return clean, nil
}

func cleanDescription(description string) (*string, error) {
	clean := text.Plain(description, true)
	length := utf8.RuneCountInString(clean)
	if length > maxDescriptionLength {
		return nil, ErrInvalidInput
	}
	if length == 0 {
		return nil, nil
	}
	return &clean, nil
}

func allowedText(field, s string) error {
	if err := text.Allowed(field, s); err != nil {
		return fmt.Errorf("%w: %w", ErrContentNotAllowed, err)
	}
	return nil
}

func autoGroupName(name, suffix string) string {
	room := maxNameLength - utf8.RuneCountInString(suffix)
	if runes := []rune(name); len(runes) > room {
		name = string(runes[:room-1]) + "…"
	}
	return name + suffix
}
