package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
)

type fakeSessions struct {
	session  *Session
	err      error
	extended *time.Time
}

func (f *fakeSessions) GetActiveSessionByHash(_ context.Context, hash []byte) (*Session, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.session == nil || string(f.session.TokenHash) != string(hash) {
		return nil, ErrSessionNotFound
	}
	return f.session, nil
}

func (f *fakeSessions) ExtendSession(_ context.Context, _ uuid.UUID, expiresAt time.Time) error {
	f.extended = &expiresAt
	return nil
}

var guardNow = time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)

func newGuardTestAPI(t *testing.T, sessions sessionStore) humatest.TestAPI {
	t.Helper()

	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	m := Module{guard: &guard{sessions: sessions, sessionTTL: 30 * 24 * time.Hour, now: func() time.Time { return guardNow }}}
	api.UseMiddleware(m.Guard(api))

	type whoami struct {
		Body struct {
			UserID    string `json:"userId"`
			SessionID string `json:"sessionId"`
		}
	}
	huma.Register(api, Authenticated(huma.Operation{Method: http.MethodGet, Path: "/protected"}),
		func(ctx context.Context, _ *struct{}) (*whoami, error) {
			out := &whoami{}
			id, ok := UserIDFrom(ctx)
			if !ok {
				return nil, errors.New("no user in context")
			}
			out.Body.UserID = id.String()
			sessionID, ok := SessionIDFrom(ctx)
			if !ok {
				return nil, errors.New("no session in context")
			}
			out.Body.SessionID = sessionID.String()
			return out, nil
		})
	huma.Register(api, Authorized(huma.Operation{Method: http.MethodGet, Path: "/moderation"}, PermissionReports),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			return nil, nil
		})
	huma.Register(api, Optional(huma.Operation{Method: http.MethodGet, Path: "/optional"}),
		func(ctx context.Context, _ *struct{}) (*whoami, error) {
			out := &whoami{}
			if id := ViewerIDFrom(ctx); id != nil {
				out.Body.UserID = id.String()
			}
			return out, nil
		})
	huma.Register(api, Authenticated(huma.Operation{Method: http.MethodPost, Path: "/write", DefaultStatus: http.StatusNoContent}),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			return nil, nil
		})
	huma.Register(api, Authenticated(AllowUnverified(huma.Operation{Method: http.MethodPost, Path: "/own", DefaultStatus: http.StatusNoContent})),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			return nil, nil
		})
	huma.Register(api, Authenticated(VerifiedOnly(huma.Operation{Method: http.MethodGet, Path: "/verified", DefaultStatus: http.StatusNoContent})),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			return nil, nil
		})
	huma.Register(api, huma.Operation{Method: http.MethodGet, Path: "/public"},
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			if _, ok := UserIDFrom(ctx); ok {
				return nil, errors.New("public route must not get a user")
			}
			return nil, nil
		})
	return api
}

func validSession(expiresIn time.Duration) (string, *Session) {
	token := GenerateSessionToken()
	hash := token.Hash()
	return token.String(), &Session{ID: uuid.New(), UserID: uuid.New(), TokenHash: hash[:], ExpiresAt: guardNow.Add(expiresIn), Verified: true}
}

func TestGuard(t *testing.T) {
	token, session := validSession(20 * 24 * time.Hour)

	t.Run("a valid bearer token reaches the handler with its user and session", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{session: session})

		rec := api.Get("/protected", "Authorization: Bearer "+token)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if want := `{"userId":"` + session.UserID.String() + `","sessionId":"` + session.ID.String() + `"}`; rec.Body.String() != want+"\n" && rec.Body.String() != want {
			t.Errorf("expected body %s, got %s", want, rec.Body.String())
		}
	})

	for name, header := range map[string]string{
		"missing header":         "",
		"wrong scheme":           "Basic " + token,
		"token that won't parse": "Bearer not-a-token",
		"unknown or expired":     "Bearer " + GenerateSessionToken().String(),
		"lowercase scheme":       "bearer " + token,
	} {
		t.Run(name+" gets the same 401", func(t *testing.T) {
			api := newGuardTestAPI(t, &fakeSessions{session: session})

			var headers []any
			if header != "" {
				headers = append(headers, "Authorization: "+header)
			}
			expectJSONError(t, api.Get("/protected", headers...), http.StatusUnauthorized, "unauthorized")
		})
	}

	t.Run("a database failure is a 500, not a 401", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{err: errors.New("connection refused")})

		expectJSONError(t, api.Get("/protected", "Authorization: Bearer "+token), http.StatusInternalServerError, "internal_error")
	})

	t.Run("public operations run without a token", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{})

		if rec := api.Get("/public"); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestGuard_OptionalSession(t *testing.T) {
	token, session := validSession(20 * 24 * time.Hour)

	t.Run("a request without a header reaches the handler as a guest", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{session: session})

		rec := api.Get("/optional")

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if want := `{"userId":"","sessionId":""}`; strings.TrimSpace(rec.Body.String()) != want {
			t.Errorf("expected body %s, got %s", want, rec.Body.String())
		}
	})

	t.Run("a valid bearer token reaches the handler with its user", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{session: session})

		rec := api.Get("/optional", "Authorization: Bearer "+token)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if want := `{"userId":"` + session.UserID.String() + `","sessionId":""}`; strings.TrimSpace(rec.Body.String()) != want {
			t.Errorf("expected body %s, got %s", want, rec.Body.String())
		}
	})

	for name, header := range map[string]string{
		"wrong scheme":           "Basic " + token,
		"token that won't parse": "Bearer not-a-token",
		"unknown or expired":     "Bearer " + GenerateSessionToken().String(),
		"lowercase scheme":       "bearer " + token,
	} {
		t.Run(name+" gets a 401 instead of the guest response", func(t *testing.T) {
			api := newGuardTestAPI(t, &fakeSessions{session: session})

			expectJSONError(t, api.Get("/optional", "Authorization: "+header), http.StatusUnauthorized, "unauthorized")
		})
	}

	t.Run("a database failure is a 500, not a guest response", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{err: errors.New("connection refused")})

		expectJSONError(t, api.Get("/optional", "Authorization: Bearer "+token), http.StatusInternalServerError, "internal_error")
	})
}

func TestOptional(t *testing.T) {
	op := Optional(huma.Operation{Method: http.MethodGet, Errors: []int{http.StatusNotFound}})

	if want := []map[string][]string{{}, {httpapi.BearerAuth: {}}}; !reflect.DeepEqual(op.Security, want) {
		t.Errorf("expected security %v, got %v", want, op.Security)
	}
	if want := []int{http.StatusNotFound, http.StatusUnauthorized}; !slices.Equal(op.Errors, want) {
		t.Errorf("expected errors %v, got %v", want, op.Errors)
	}
}

func TestGuard_Roles(t *testing.T) {
	for _, tc := range []struct {
		name        string
		roles       []Role
		permissions []Permission
		want        int
	}{
		{"a student gets 403 on a permission-gated operation", nil, nil, http.StatusForbidden},
		{"a role with the permission passes", nil, []Permission{PermissionReports}, http.StatusNoContent},
		{"a role without the permission gets 403", nil, []Permission{PermissionHousing}, http.StatusForbidden},
		{"an admin passes whatever their stored permissions", []Role{RoleAdmin}, nil, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, session := validSession(20 * 24 * time.Hour)
			session.Roles = tc.roles
			session.Permissions = tc.permissions
			api := newGuardTestAPI(t, &fakeSessions{session: session})

			rec := api.Get("/moderation", "Authorization: Bearer "+token)
			if tc.want == http.StatusForbidden {
				expectJSONError(t, rec, http.StatusForbidden, "forbidden")
				return
			}
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("a role-gated operation without a session gets 401, not 403", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{})

		expectJSONError(t, api.Get("/moderation"), http.StatusUnauthorized, "unauthorized")
	})

	t.Run("a student keeps access to operations without roles", func(t *testing.T) {
		token, session := validSession(20 * 24 * time.Hour)
		api := newGuardTestAPI(t, &fakeSessions{session: session})

		if rec := api.Get("/protected", "Authorization: Bearer "+token); rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestGuard_Verified(t *testing.T) {
	for _, tc := range []struct {
		name     string
		verified bool
		path     string
		get      bool
		want     int
	}{
		{"an unverified student gets 403 not_verified on a write", false, "/write", false, http.StatusForbidden},
		{"an unverified student can read", false, "/protected", true, http.StatusOK},
		{"an unverified student gets 403 not_verified on a verified-only read", false, "/verified", true, http.StatusForbidden},
		{"a verified student can call a verified-only read", true, "/verified", true, http.StatusNoContent},
		{"an unverified student can call an operation that allows them", false, "/own", false, http.StatusNoContent},
		{"a verified student can write", true, "/write", false, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, session := validSession(20 * 24 * time.Hour)
			session.Verified = tc.verified
			api := newGuardTestAPI(t, &fakeSessions{session: session})

			var rec *httptest.ResponseRecorder
			if tc.get {
				rec = api.Get(tc.path, "Authorization: Bearer "+token)
			} else {
				rec = api.Post(tc.path, "Authorization: Bearer "+token)
			}
			if tc.want == http.StatusForbidden {
				expectJSONError(t, rec, http.StatusForbidden, "not_verified")
				return
			}
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("a write without a session still gets 401", func(t *testing.T) {
		api := newGuardTestAPI(t, &fakeSessions{})

		expectJSONError(t, api.Post("/write"), http.StatusUnauthorized, "unauthorized")
	})
}

func TestAuthenticated_Errors(t *testing.T) {
	for _, tc := range []struct {
		name string
		op   huma.Operation
		want []int
	}{
		{"a read lists only 401", huma.Operation{Method: http.MethodGet}, []int{http.StatusUnauthorized}},
		{"a write lists 401 and 403", huma.Operation{Method: http.MethodPost}, []int{http.StatusUnauthorized, http.StatusForbidden}},
		{"a write open to unverified students lists only 401", AllowUnverified(huma.Operation{Method: http.MethodPost}), []int{http.StatusUnauthorized}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Authenticated(tc.op).Errors; !slices.Equal(got, tc.want) {
				t.Errorf("expected errors %v, got %v", tc.want, got)
			}
		})
	}
}

func TestAuthorized(t *testing.T) {
	op := Authorized(huma.Operation{Errors: []int{http.StatusBadRequest}}, PermissionReports, PermissionBans)

	if want := []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden}; !slices.Equal(op.Errors, want) {
		t.Errorf("expected errors %v, got %v", want, op.Errors)
	}
	if len(op.Security) != 1 || len(op.Security[0][httpapi.BearerAuth]) != 0 {
		t.Errorf("expected plain bearer security, got %v", op.Security)
	}
	if got := requiredPermissions(&op); !slices.Equal(got, []string{"reports", "bans"}) {
		t.Errorf("expected the permissions in the operation, got %v", got)
	}
}

func TestGuard_SlidingExpiry(t *testing.T) {
	const ttl = 30 * 24 * time.Hour

	for _, tc := range []struct {
		name       string
		expiresIn  time.Duration
		wantExtend bool
	}{
		{"more than half the TTL left: no write", ttl/2 + time.Minute, false},
		{"less than half the TTL left: pushed to now + TTL", ttl/2 - time.Minute, true},
		{"about to expire: pushed to now + TTL", time.Minute, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, session := validSession(tc.expiresIn)
			sessions := &fakeSessions{session: session}
			g := &guard{sessions: sessions, sessionTTL: ttl, now: func() time.Time { return guardNow }}

			if _, err := g.authenticate(context.Background(), "Bearer "+token); err != nil {
				t.Fatalf("authenticate failed: %v", err)
			}

			if !tc.wantExtend {
				if sessions.extended != nil {
					t.Errorf("expected no extension, got %v", sessions.extended)
				}
				return
			}
			if sessions.extended == nil || !sessions.extended.Equal(guardNow.Add(ttl)) {
				t.Errorf("expected expiry %v, got %v", guardNow.Add(ttl), sessions.extended)
			}
		})
	}
}

func TestSessionRepository_ExtendSession(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	repo := NewSessionRepository(database.New(pool))
	user := upsertTestUser(t, pool, NewUserRepository(database.New(pool)), Identity{UniversityID: uniKUL, Email: testEmail()})

	token := GenerateSessionToken()
	hash := token.Hash()
	s, err := repo.CreateSession(ctx, user.ID, hash[:], time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	later := time.Now().Add(48 * time.Hour).Truncate(time.Microsecond)
	if err := repo.ExtendSession(ctx, s.ID, later); err != nil {
		t.Fatalf("ExtendSession failed: %v", err)
	}
	if err := repo.ExtendSession(ctx, s.ID, time.Now().Add(2*time.Hour)); err != nil {
		t.Fatalf("ExtendSession failed: %v", err)
	}

	got, err := repo.GetActiveSessionByHash(ctx, hash[:])
	if err != nil {
		t.Fatalf("GetActiveSessionByHash failed: %v", err)
	}
	if !got.ExpiresAt.Equal(later) {
		t.Errorf("expected expiry %v, got %v (an earlier time must never shorten a session)", later, got.ExpiresAt)
	}
}

func TestRolesFrom(t *testing.T) {
	t.Run("the roles of the session are in the context", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), principalKey{}, principal{roles: []Role{RoleAdmin, RoleModerator}})

		roles, ok := RolesFrom(ctx)
		if !ok || !slices.Equal(roles, []Role{RoleAdmin, RoleModerator}) {
			t.Errorf("RolesFrom = %v, %v", roles, ok)
		}
	})

	t.Run("a context without a session has no roles", func(t *testing.T) {
		if roles, ok := RolesFrom(context.Background()); ok || roles != nil {
			t.Errorf("RolesFrom = %v, %v", roles, ok)
		}
	})
}
