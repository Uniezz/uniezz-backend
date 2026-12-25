package posthog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in queryRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Query.Kind != "HogQLQuery" || in.Query.Query != "SELECT 1" {
			t.Errorf("request = %+v, %v", in, err)
		}
		if r.URL.Path != "/api/projects/7/query/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer key" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"detail":"missing scope"}`))
			return
		}
		_, _ = w.Write([]byte(`{"results":[["2026-12-24",["a","b"]]]}`))
	}))
	defer server.Close()

	rows, err := New(server.URL, "key", "7").Query(context.Background(), "SELECT 1")
	if err != nil || len(rows) != 1 || len(rows[0]) != 2 || string(rows[0][1]) != `["a","b"]` {
		t.Errorf("rows = %s, %v", rows, err)
	}
	if _, err := New(server.URL, "other", "7").Query(context.Background(), "SELECT 1"); err == nil || !strings.Contains(err.Error(), "missing scope") {
		t.Errorf("err = %v, want PostHog's reason", err)
	}
	if _, err := New(server.URL, "", "7").Query(context.Background(), "SELECT 1"); !errors.Is(err, ErrDisabled) {
		t.Errorf("err = %v, want ErrDisabled", err)
	}
}
