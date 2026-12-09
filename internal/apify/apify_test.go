package apify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testToken   = "apify_api_secret"
	testMapsURL = "https://maps.app.goo.gl/abc123"
)

const placeFixture = `[{
	"placeId": "ChIJ0000000000000000000000",
	"title": "DS Femina",
	"address": "Radziszewskiego 17, 20-031 Lublin",
	"location": {"lat": 51.2441, "lng": 22.5426},
	"totalScore": 3.9,
	"reviewsCount": 214,
	"imageUrls": ["https://lh5.googleusercontent.com/p/a", "https://lh5.googleusercontent.com/p/b"],
	"reviews": [
		{"reviewId": "r1", "stars": 4, "text": "Clean rooms", "publishedAtDate": "2026-10-01T12:00:00.000Z", "reviewImageUrls": ["https://lh5.googleusercontent.com/p/c"], "name": "Jan K."},
		{"reviewId": "r2", "stars": 2, "text": null, "publishedAtDate": "2026-09-01T12:00:00.000Z"},
		{"stars": 5, "text": "no id"}
	]
}]`

func TestPlace(t *testing.T) {
	t.Run("runs the actor for the maps url and maps the first item", func(t *testing.T) {
		var input map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/v2/acts/compass~crawler-google-places/run-sync-get-dataset-items" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
				t.Errorf("Authorization = %q", got)
			}
			if r.URL.Query().Get("token") != "" {
				t.Error("token is in the query string")
			}
			if r.URL.Query().Get("maxTotalChargeUsd") == "" || r.URL.Query().Get("timeout") == "" {
				t.Errorf("query = %q, want timeout and maxTotalChargeUsd", r.URL.RawQuery)
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Errorf("decode input: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(placeFixture))
		}))
		t.Cleanup(server.Close)

		place, err := New(server.URL, testToken).Place(context.Background(), testMapsURL)
		if err != nil {
			t.Fatalf("place: %v", err)
		}

		urls, _ := input["startUrls"].([]any)
		var first map[string]any
		if len(urls) == 1 {
			first, _ = urls[0].(map[string]any)
		}
		if len(urls) != 1 || first["url"] != testMapsURL {
			t.Errorf("startUrls = %v", input["startUrls"])
		}
		if input["scrapeReviewsPersonalData"] != false || input["scrapeImageAuthors"] != false {
			t.Errorf("personal data is requested: %v", input)
		}
		if input["maxImages"] != float64(maxImages) || input["maxReviews"] != float64(maxReviews) {
			t.Errorf("limits = %v / %v", input["maxImages"], input["maxReviews"])
		}

		if place.PlaceID != "ChIJ0000000000000000000000" || place.Title != "DS Femina" || place.ReviewsCount != 214 {
			t.Errorf("place = %+v", place)
		}
		if place.Location == nil || place.Location.Lat != 51.2441 || place.TotalScore == nil || *place.TotalScore != 3.9 {
			t.Errorf("location or score = %+v %v", place.Location, place.TotalScore)
		}
		if len(place.ImageURLs) != 2 {
			t.Errorf("image urls = %v", place.ImageURLs)
		}
		if len(place.Reviews) != 2 {
			t.Fatalf("reviews = %+v, want the two with an id", place.Reviews)
		}
		if r := place.Reviews[0]; r.ReviewID != "r1" || r.Stars != 4 || r.Text != "Clean rooms" || r.PublishedAt == nil || len(r.ReviewImageURLs) != 1 {
			t.Errorf("first review = %+v", r)
		}
		if r := place.Reviews[1]; r.Text != "" {
			t.Errorf("review without text = %+v", r)
		}
	})

	t.Run("an empty dataset is a place not found", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[]`))
		}))
		t.Cleanup(server.Close)

		if _, err := New(server.URL, testToken).Place(context.Background(), testMapsURL); !errors.Is(err, ErrPlaceNotFound) {
			t.Errorf("err = %v, want ErrPlaceNotFound", err)
		}
	})

	t.Run("an apify error carries its type and message but not the token", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusRequestTimeout)
			_, _ = w.Write([]byte(`{"error":{"type":"run-timeout-exceeded","message":"Actor run exceeded the timeout"}}`))
		}))
		t.Cleanup(server.Close)

		_, err := New(server.URL, testToken).Place(context.Background(), testMapsURL)
		if err == nil || !strings.Contains(err.Error(), "run-timeout-exceeded") {
			t.Fatalf("err = %v", err)
		}
		if strings.Contains(err.Error(), testToken) {
			t.Errorf("error leaks the token: %v", err)
		}
	})

	t.Run("a refused run is rejected, a timed out one is not", func(t *testing.T) {
		status := http.StatusBadRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":{"type":"max-total-charge-usd-below-minimum","message":"too low"}}`))
		}))
		t.Cleanup(server.Close)

		if _, err := New(server.URL, testToken).Place(context.Background(), testMapsURL); !errors.Is(err, ErrRejected) {
			t.Errorf("400: err = %v, want ErrRejected", err)
		}
		status = http.StatusRequestTimeout
		if _, err := New(server.URL, testToken).Place(context.Background(), testMapsURL); err == nil || errors.Is(err, ErrRejected) {
			t.Errorf("408: err = %v, want a retryable error", err)
		}
	})

	t.Run("without a token nothing is called", func(t *testing.T) {
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
		t.Cleanup(server.Close)

		client := New(server.URL, "")
		if client.Enabled() {
			t.Error("client without a token is enabled")
		}
		if _, err := client.Place(context.Background(), testMapsURL); !errors.Is(err, ErrDisabled) {
			t.Errorf("err = %v, want ErrDisabled", err)
		}
		if calls != 0 {
			t.Errorf("calls = %d, want 0", calls)
		}
	})
}
