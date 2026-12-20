package translate

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fakeGoogle(t *testing.T, status int, answer string, got *translateRequest) Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/language/translate/v2" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("query = %q, the key must not be in the URL", r.URL.RawQuery)
		}
		if k := r.Header.Get("X-Goog-Api-Key"); k != "test-key" {
			t.Errorf("api key header = %q", k)
		}
		if got != nil {
			if err := json.NewDecoder(r.Body).Decode(got); err != nil {
				t.Errorf("decode request: %v", err)
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "test-key")
}

func TestTranslate(t *testing.T) {
	t.Run("a client without a key translates nothing", func(t *testing.T) {
		_, _, err := New(APIURL, "").Translate(context.Background(), []string{"cześć"}, "pl", English)
		if !errors.Is(err, ErrDisabled) {
			t.Errorf("err = %v, want ErrDisabled", err)
		}
	})

	t.Run("empty texts are not sent and stay empty in place", func(t *testing.T) {
		var req translateRequest
		c := fakeGoogle(t, http.StatusOK, `{"data":{"translations":[{"translatedText":"Hello"}]}}`, &req)

		out, detected, err := c.Translate(context.Background(), []string{"", "Привіт", "  "}, "uk", English)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(req.Q) != 1 || req.Q[0] != "Привіт" {
			t.Errorf("sent q = %q", req.Q)
		}
		if req.Source != "uk" || req.Target != "en" || req.Format != "text" {
			t.Errorf("sent source %q target %q format %q", req.Source, req.Target, req.Format)
		}
		if len(out) != 3 || out[0] != "" || out[1] != "Hello" || out[2] != "" {
			t.Errorf("out = %q", out)
		}
		if detected != "uk" {
			t.Errorf("detected = %q, want the given source", detected)
		}
	})

	t.Run("only empty texts make no request", func(t *testing.T) {
		c := New("http://127.0.0.1:1", "test-key")
		out, _, err := c.Translate(context.Background(), []string{"", " "}, "pl", English)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(out) != 2 {
			t.Errorf("out = %q", out)
		}
	})

	t.Run("without a source google's detected language is returned", func(t *testing.T) {
		var req translateRequest
		c := fakeGoogle(t, http.StatusOK, `{"data":{"translations":[{"translatedText":"Hallo","detectedSourceLanguage":"de"},{"translatedText":"Welt","detectedSourceLanguage":"de"}]}}`, &req)

		out, detected, err := c.Translate(context.Background(), []string{"Hello", "World"}, "", Polish)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if req.Source != "" {
			t.Errorf("sent source %q, want none", req.Source)
		}
		if detected != "de" || out[0] != "Hallo" || out[1] != "Welt" {
			t.Errorf("out = %q, detected = %q", out, detected)
		}
	})

	t.Run("an undetermined language is not returned", func(t *testing.T) {
		c := fakeGoogle(t, http.StatusOK, `{"data":{"translations":[{"translatedText":"?","detectedSourceLanguage":"und"},{"translatedText":"x","detectedSourceLanguage":"Not A Code"}]}}`, nil)
		_, detected, err := c.Translate(context.Background(), []string{"?", "x"}, "", Polish)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if detected != "" {
			t.Errorf("detected = %q, want none", detected)
		}
	})

	t.Run("a bad request is rejected for good", func(t *testing.T) {
		c := fakeGoogle(t, http.StatusBadRequest, `{"error":{"status":"INVALID_ARGUMENT","message":"API key not valid"}}`, nil)
		_, _, err := c.Translate(context.Background(), []string{"cześć"}, "pl", English)
		if !errors.Is(err, ErrRejected) {
			t.Errorf("err = %v, want ErrRejected", err)
		}
	})

	t.Run("quota and server errors can be retried", func(t *testing.T) {
		for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusInternalServerError} {
			c := fakeGoogle(t, status, `{"error":{"status":"RESOURCE_EXHAUSTED","message":"quota"}}`, nil)
			_, _, err := c.Translate(context.Background(), []string{"cześć"}, "pl", English)
			if err == nil || errors.Is(err, ErrRejected) {
				t.Errorf("status %d: err = %v, want a retryable error", status, err)
			}
		}
	})

	t.Run("a short answer is an error", func(t *testing.T) {
		c := fakeGoogle(t, http.StatusOK, `{"data":{"translations":[]}}`, nil)
		_, _, err := c.Translate(context.Background(), []string{"cześć"}, "pl", English)
		if err == nil {
			t.Error("err = nil, want an error")
		}
	})
}

func TestReadingLanguage(t *testing.T) {
	cases := []struct {
		name      string
		user      string
		translate bool
		want      Language
	}{
		{"polish reads polish", "pl", true, Polish},
		{"english reads english", "en", true, English},
		{"ukrainian reads ukrainian", "uk", true, Ukrainian},
		{"russian reads russian", "ru", true, Russian},
		{"belarusian reads russian", "be", true, Russian},
		{"german reads english", "de", true, English},
		{"spanish reads english", "es", true, English},
		{"translation off reads the original", "pl", false, Original},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReadingLanguage(tc.user, tc.translate); got != tc.want {
				t.Errorf("ReadingLanguage(%q, %v) = %q, want %q", tc.user, tc.translate, got, tc.want)
			}
		})
	}
}
