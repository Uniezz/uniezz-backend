// Package apify reads one Google Maps place through the Apify Actor
// compass/crawler-google-places. A client without a token reads nothing, so
// local runs and tests never spend Apify credit.
package apify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	APIURL = "https://api.apify.com"

	actorID      = "compass~crawler-google-places"
	runTimeout   = 280 * time.Second
	httpTimeout  = 300 * time.Second
	maxImages    = 20
	maxReviews   = 30
	maxChargeUSD = "0.50"
	language     = "pl"
	maxBody      = 8 << 20
	maxErrorBody = 4 << 10
)

var (
	ErrDisabled      = errors.New("apify token not configured")
	ErrPlaceNotFound = errors.New("place not found")
	ErrRejected      = errors.New("apify rejected the run")
)

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func New(baseURL, token string) Client {
	return Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: httpTimeout},
	}
}

func (c Client) Enabled() bool {
	return c.token != ""
}

type Place struct {
	PlaceID      string
	Title        string
	Address      string
	Location     *Location
	TotalScore   *float64
	ReviewsCount int
	ImageURLs    []string
	Reviews      []Review
}

type Location struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type Review struct {
	ReviewID        string
	Stars           int
	Text            string
	PublishedAt     *time.Time
	ReviewImageURLs []string
}

type startURL struct {
	URL string `json:"url"`
}

type runInput struct {
	StartURLs                 []startURL `json:"startUrls"`
	MaxCrawledPlacesPerSearch int        `json:"maxCrawledPlacesPerSearch"`
	Language                  string     `json:"language"`
	ScrapePlaceDetailPage     bool       `json:"scrapePlaceDetailPage"`
	MaxImages                 int        `json:"maxImages"`
	ScrapeImageAuthors        bool       `json:"scrapeImageAuthors"`
	MaxReviews                int        `json:"maxReviews"`
	ReviewsSort               string     `json:"reviewsSort"`
	ScrapeReviewsPersonalData bool       `json:"scrapeReviewsPersonalData"`
	IncludeWebResults         bool       `json:"includeWebResults"`
}

type placeItem struct {
	PlaceID      string       `json:"placeId"`
	Title        string       `json:"title"`
	Address      string       `json:"address"`
	Location     *Location    `json:"location"`
	TotalScore   *float64     `json:"totalScore"`
	ReviewsCount int          `json:"reviewsCount"`
	ImageURLs    []string     `json:"imageUrls"`
	Reviews      []reviewItem `json:"reviews"`
}

type reviewItem struct {
	ReviewID        string     `json:"reviewId"`
	Stars           int        `json:"stars"`
	Text            *string    `json:"text"`
	PublishedAtDate *time.Time `json:"publishedAtDate"`
	ReviewImageURLs []string   `json:"reviewImageUrls"`
}

type errorAnswer struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c Client) Place(ctx context.Context, mapsURL string) (Place, error) {
	if !c.Enabled() {
		return Place{}, ErrDisabled
	}

	body, err := json.Marshal(runInput{
		StartURLs:                 []startURL{{URL: mapsURL}},
		MaxCrawledPlacesPerSearch: 1,
		Language:                  language,
		ScrapePlaceDetailPage:     true,
		MaxImages:                 maxImages,
		MaxReviews:                maxReviews,
		ReviewsSort:               "newest",
	})
	if err != nil {
		return Place{}, fmt.Errorf("encode input: %w", err)
	}

	query := url.Values{}
	query.Set("timeout", strconv.Itoa(int(runTimeout.Seconds())))
	query.Set("maxTotalChargeUsd", maxChargeUSD)
	endpoint := c.baseURL + "/v2/acts/" + actorID + "/run-sync-get-dataset-items?" + query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Place{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return Place{}, fmt.Errorf("run actor: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var answer errorAnswer
		_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&answer)
		err := fmt.Errorf("run actor: apify answered %d: %s: %s", resp.StatusCode, answer.Error.Type, answer.Error.Message)
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
			return Place{}, errors.Join(ErrRejected, err)
		}
		return Place{}, err
	}

	var items []placeItem
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&items); err != nil {
		return Place{}, fmt.Errorf("decode items: %w", err)
	}
	if len(items) == 0 || items[0].PlaceID == "" {
		return Place{}, ErrPlaceNotFound
	}

	item := items[0]
	place := Place{
		PlaceID:      item.PlaceID,
		Title:        item.Title,
		Address:      item.Address,
		Location:     item.Location,
		TotalScore:   item.TotalScore,
		ReviewsCount: item.ReviewsCount,
		ImageURLs:    item.ImageURLs,
		Reviews:      make([]Review, 0, len(item.Reviews)),
	}
	for _, r := range item.Reviews {
		if r.ReviewID == "" {
			continue
		}
		review := Review{
			ReviewID:        r.ReviewID,
			Stars:           r.Stars,
			PublishedAt:     r.PublishedAtDate,
			ReviewImageURLs: r.ReviewImageURLs,
		}
		if r.Text != nil {
			review.Text = *r.Text
		}
		place.Reviews = append(place.Reviews, review)
	}
	return place, nil
}
