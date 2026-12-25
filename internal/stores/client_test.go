package stores

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRatings(t *testing.T) {
	const app = `{"@type":"SoftwareApplication","name":"uniezz"`
	five := &Rating{Average: 4.5, Count: 5}
	tests := []struct {
		name    string
		status  int
		body    string
		read    func(Client) (*Rating, error)
		want    *Rating
		wantErr bool
	}{
		{"app store rating", 200, `{"results":[{"averageUserRating":4.5,"userRatingCount":5}]}`, readApple, five, false},
		{"app store without ratings", 200, `{"results":[{"averageUserRating":0,"userRatingCount":0}]}`, readApple, nil, false},
		{"app store does not know the app", 200, `{"results":[]}`, readApple, nil, true},
		{"app store is down", 503, ``, readApple, nil, true},
		{"google play rating", 200, app + `,"aggregateRating":{"@type":"AggregateRating","ratingValue":"4.5","ratingCount":"5"}}`, readGoogle, five, false},
		{"google play without a rating", 200, app + `}`, readGoogle, nil, false},
		{"google play serves another page", 200, `<html>consent</html>`, readGoogle, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			got, err := tc.read(New(server.URL, server.URL))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want an error: %v", err, tc.wantErr)
			}
			if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
				t.Errorf("rating = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func readApple(c Client) (*Rating, error)  { return c.AppStore(context.Background()) }
func readGoogle(c Client) (*Rating, error) { return c.GooglePlay(context.Background()) }
