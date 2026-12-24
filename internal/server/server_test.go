package server

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

func productionConfig(usos map[string]config.UsosCredentials) *config.Config {
	return &config.Config{
		Env:               "production",
		BackendPublicURL:  "https://api.test",
		UsosConfigs:       usos,
		S3Region:          "us-east-1",
		S3Bucket:          "test-bucket",
		S3Endpoint:        "http://127.0.0.1:1",
		S3AccessKeyID:     "test-access-key",
		S3SecretAccessKey: "test-secret-key",
	}
}

func TestNew(t *testing.T) {
	full := map[string]config.UsosCredentials{
		"umcs":  {BaseURL: "https://apps.umcs.pl", ConsumerKey: "key", ConsumerSecret: "secret"},
		"umlub": {BaseURL: "https://usosapps.umlub.pl", ConsumerKey: "key", ConsumerSecret: "secret"},
	}

	t.Run("builds every module with full config", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		if _, err := New(ctx, nil, productionConfig(full)); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
	})

	t.Run("returns the module error instead of panicking", func(t *testing.T) {
		empty := map[string]config.UsosCredentials{"umcs": {BaseURL: "https://apps.umcs.pl"}}
		if _, err := New(context.Background(), nil, productionConfig(empty)); err == nil {
			t.Error("expected an error for empty USOS credentials, got nil")
		}
	})
}

func TestModules_ZeroValueRegistersEveryOperation(t *testing.T) {
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	Modules{}.Register(api)

	for _, path := range []string{"/auth/usos/start", "/auth/usos/callback", "/auth/exchange"} {
		if api.OpenAPI().Paths[path] == nil {
			t.Errorf("%s is missing from the spec", path)
		}
	}
}

var publicOutsideAuth = map[string]bool{
	"GET /profiles/count":              true,
	"POST /campaigns/unsubscribe/{id}": true,
	"POST /campaigns/webhooks/resend":  true,
}

var guestOperations = map[string]bool{
	"GET /faq":                               true,
	"GET /housing/dorms":                     true,
	"GET /housing/dorms/{id}":                true,
	"GET /housing/dorms/{id}/reviews":        true,
	"GET /housing/dorms/{id}/photos":         true,
	"GET /housing/dorms/{id}/google-reviews": true,
	"GET /study/programmes":                  true,
	"GET /study/courses":                     true,
	"GET /study/courses/similar":             true,
	"GET /study/courses/{id}":                true,
	"GET /study/courses/{id}/comments":       true,
	"GET /study/courses/{id}/files":          true,
	"GET /study/files":                       true,
	"GET /study/professors":                  true,
	"GET /study/professors/{id}":             true,
	"GET /study/professors/{id}/reviews":     true,
}

func TestModules_OnlyListedRoutesSkipTheSession(t *testing.T) {
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	Modules{}.Register(api)

	for path, item := range api.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			key := op.Method + " " + path
			adminWrite := strings.HasPrefix(path, "/auth/universities") && op.Method != http.MethodGet
			adminWrite = adminWrite || strings.HasPrefix(path, "/auth/roles") || path == "/auth/permissions"
			public := strings.HasPrefix(path, "/auth/") && !strings.HasPrefix(path, "/auth/invites/") && !strings.HasPrefix(path, "/auth/me/") && !adminWrite
			public = public || publicOutsideAuth[key]

			optional := slices.ContainsFunc(op.Security, func(req map[string][]string) bool { return len(req) == 0 })
			switch {
			case public && len(op.Security) > 0:
				t.Errorf("%s: expected no security, got %v", key, op.Security)
			case !public && len(op.Security) == 0:
				t.Errorf("%s: expected a session, got no security", key)
			case optional != guestOperations[key]:
				t.Errorf("%s: guest list says %v, but optional session is %v", key, guestOperations[key], optional)
			}
		}
	}

	for key := range guestOperations {
		method, path, _ := strings.Cut(key, " ")
		if item := api.OpenAPI().Paths[path]; item == nil || operationFor(item, method) == nil {
			t.Errorf("%s is in the guest list but not registered", key)
		}
	}
}

var unverifiedOperations = map[string]bool{
	"POST /auth/me/otp":                          true,
	"POST /auth/me/usos":                         true,
	"POST /auth/me/usos/confirm":                 true,
	"DELETE /chat/conversations/{id}/members/me": true,
	"PATCH /chat/conversations/{id}/me":          true,
	"PUT /chat/conversations/{id}/read":          true,
	"DELETE /connections/blocks/{id}":            true,
	"DELETE /feed/posts/{id}/save":               true,
	"DELETE /profile/avatar":                     true,
	"DELETE /profile/banner":                     true,
	"DELETE /profile/me":                         true,
	"DELETE /profile/photos/{id}":                true,
	"DELETE /profile/programmes/{id}":            true,
	"DELETE /push/notifications/me":              true,
	"DELETE /push/notifications/{id}":            true,
	"DELETE /push/tokens/me":                     true,
	"PATCH /connections/me":                      true,
	"PATCH /profile/me":                          true,
	"PATCH /push/settings/me":                    true,
	"PUT /campaigns/{id}/opened":                 true,
	"POST /media/uploads":                        true,
	"POST /moderation/verifications":             true,
	"POST /profile/photos":                       true,
	"POST /profile/programmes":                   true,
	"POST /reports":                              true,
	"PUT /connections/blocks/{id}":               true,
	"PUT /feed/posts/{id}/save":                  true,
	"PUT /profile/onboarding":                    true,
	"POST /profile/onboarding":                   true,
	"PUT /profile/photos":                        true,
	"PUT /profile/programmes/{id}":               true,
	"PUT /push/tokens/me":                        true,
}

func TestModules_OnlyListedWritesAllowUnverifiedStudents(t *testing.T) {
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	Modules{}.Register(api)

	for path, item := range api.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil || len(op.Security) == 0 {
				continue
			}
			key := op.Method + " " + path
			allowed, _ := op.Metadata["allowUnverified"].(bool)
			if allowed != unverifiedOperations[key] {
				t.Errorf("%s: unverified list says %v, but the operation allows unverified students: %v", key, unverifiedOperations[key], allowed)
			}
			if !allowed && !slices.Contains(op.Errors, http.StatusForbidden) {
				t.Errorf("%s: expected 403 in errors for unverified students, got %v", key, op.Errors)
			}
		}
	}

	for key := range unverifiedOperations {
		method, path, _ := strings.Cut(key, " ")
		if item := api.OpenAPI().Paths[path]; item == nil || operationFor(item, method) == nil {
			t.Errorf("%s is in the unverified list but not registered", key)
		}
	}
}

func operationFor(item *huma.PathItem, method string) *huma.Operation {
	switch method {
	case http.MethodGet:
		return item.Get
	case http.MethodPost:
		return item.Post
	case http.MethodPut:
		return item.Put
	case http.MethodPatch:
		return item.Patch
	case http.MethodDelete:
		return item.Delete
	}
	return nil
}
