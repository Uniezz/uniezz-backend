package housing

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/text"
)

const (
	minNameLength           = 3
	maxNameLength           = 150
	maxAddressLength        = 300
	maxDescriptionLength    = 5000
	maxReviewLength         = 1000
	minRating               = 1
	maxRating               = 5
	maxMapsURLLength        = 500
	maxGoogleReviewChars    = 4000
	maxGoogleReviewIDLength = 500
	maxSourceURLLength      = 2000
	maxUniversities         = 10
	maxPricePLN             = 100000
	dateLayout              = time.DateOnly
)

var mapsShortHosts = []string{"maps.app.goo.gl", "goo.gl"}

var mapsHosts = []string{"google.com", "www.google.com", "maps.google.com", "google.pl", "www.google.pl", "maps.google.pl"}

func cleanName(s string) (string, error) {
	clean := strings.Join(strings.Fields(text.Plain(s, false)), " ")
	if n := utf8.RuneCountInString(clean); n < minNameLength || n > maxNameLength {
		return "", ErrInvalidInput
	}
	if err := text.Allowed("name", clean); err != nil {
		return "", fmt.Errorf("%w: %w", ErrContentNotAllowed, err)
	}
	return clean, nil
}

func cleanAddress(s *string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	clean := strings.Join(strings.Fields(text.Plain(*s, false)), " ")
	if clean == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(clean) > maxAddressLength {
		return nil, ErrInvalidInput
	}
	return &clean, nil
}

func cleanDescription(s *string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	clean := text.Plain(*s, true)
	if clean == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(clean) > maxDescriptionLength {
		return nil, ErrInvalidInput
	}
	if err := text.Allowed("description", clean); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrContentNotAllowed, err)
	}
	return &clean, nil
}

func cleanReview(s string) (string, error) {
	clean := text.Plain(s, true)
	if n := utf8.RuneCountInString(clean); n == 0 || n > maxReviewLength {
		return "", ErrInvalidInput
	}
	if err := text.Allowed("content", clean); err != nil {
		return "", fmt.Errorf("%w: %w", ErrContentNotAllowed, err)
	}
	return clean, nil
}

func cleanGoogleReview(s string) string {
	clean := text.Plain(s, true)
	if utf8.RuneCountInString(clean) <= maxGoogleReviewChars {
		return clean
	}
	return string([]rune(clean)[:maxGoogleReviewChars])
}

func cleanMapsURL(s *string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	raw := strings.TrimSpace(*s)
	if raw == "" {
		return nil, nil
	}
	if len(raw) > maxMapsURLLength {
		return nil, ErrInvalidMapsURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil, ErrInvalidMapsURL
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case slices.Contains(mapsShortHosts, host) && len(u.Path) > 1:
	case slices.Contains(mapsHosts, host) && (strings.HasPrefix(u.Path, "/maps") || host == "maps.google.com" || host == "maps.google.pl"):
	default:
		return nil, ErrInvalidMapsURL
	}
	u.Fragment = ""
	clean := u.String()
	return &clean, nil
}

func cleanUniversityIDs(ids []string) ([]string, error) {
	clean := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" {
			return nil, ErrInvalidInput
		}
		if !slices.Contains(clean, id) {
			clean = append(clean, id)
		}
	}
	if len(clean) > maxUniversities {
		return nil, ErrInvalidInput
	}
	slices.Sort(clean)
	return clean, nil
}
