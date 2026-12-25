// Package stores reads the app's public rating in the App Store and Google Play.
package stores

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	AppStoreURL   = "https://itunes.apple.com"
	GooglePlayURL = "https://play.google.com"

	// both stores keep a rating per country, and the students are in Poland
	appStorePath   = "/lookup?id=6835052645&country=pl"
	googlePlayPath = "/store/apps/details?id=com.uniezz&hl=en&gl=PL"

	httpTimeout = 8 * time.Second
	maxBody     = 8 << 20
)

// The page carries the rating as schema.org data, and leaves it out until Google shows one.
var (
	googlePlayApp    = regexp.MustCompile(`"@type":"SoftwareApplication"`)
	googlePlayRating = regexp.MustCompile(`"aggregateRating":(\{[^}]*\})`)
)

type Rating struct {
	Average float64
	Count   int
}

type Client struct {
	appStoreURL   string
	googlePlayURL string
	http          *http.Client
}

func New(appStoreURL, googlePlayURL string) Client {
	return Client{
		appStoreURL:   strings.TrimRight(appStoreURL, "/"),
		googlePlayURL: strings.TrimRight(googlePlayURL, "/"),
		http:          &http.Client{Timeout: httpTimeout},
	}
}

type appStoreAnswer struct {
	Results []struct {
		Average float64 `json:"averageUserRating"`
		Count   int     `json:"userRatingCount"`
	} `json:"results"`
}

// AppStore returns nil when nobody has rated the app.
func (c Client) AppStore(ctx context.Context) (*Rating, error) {
	body, err := c.get(ctx, c.appStoreURL+appStorePath)
	if err != nil {
		return nil, fmt.Errorf("read app store rating: %w", err)
	}
	var answer appStoreAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("decode app store rating: %w", err)
	}
	if len(answer.Results) == 0 {
		return nil, errors.New("read app store rating: app not found")
	}
	if answer.Results[0].Count == 0 {
		return nil, nil
	}
	return &Rating{Average: answer.Results[0].Average, Count: answer.Results[0].Count}, nil
}

type googlePlayAnswer struct {
	Average float64 `json:"ratingValue,string"`
	Count   int     `json:"ratingCount,string"`
}

// GooglePlay returns nil while the store shows no rating yet.
func (c Client) GooglePlay(ctx context.Context) (*Rating, error) {
	body, err := c.get(ctx, c.googlePlayURL+googlePlayPath)
	if err != nil {
		return nil, fmt.Errorf("read google play rating: %w", err)
	}
	if !googlePlayApp.Match(body) {
		return nil, errors.New("read google play rating: no app data on the page")
	}
	match := googlePlayRating.FindSubmatch(body)
	if match == nil {
		return nil, nil
	}
	var answer googlePlayAnswer
	if err := json.Unmarshal(match[1], &answer); err != nil {
		return nil, fmt.Errorf("decode google play rating: %w", err)
	}
	return &Rating{Average: answer.Average, Count: answer.Count}, nil
}

func (c Client) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}
