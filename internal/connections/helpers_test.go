package connections

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/chat"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/study"
	"github.com/Uniezz/uniezz-backend/internal/telegram"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if testing.Short() {
		t.Skip("Skipping database integration test in short mode")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("Skipping database integration test because DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := database.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("Failed to create database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type testEnv struct {
	pool   *pgxpool.Pool
	api    humatest.TestAPI
	module Module
	push   *fakePush
	chats  *fakeChat
	tag    string
}

type fakeChat struct {
	mu     sync.Mutex
	opened [][2]uuid.UUID
}

func (f *fakeChat) OpenConnectionChat(_ context.Context, userID, otherID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, [2]uuid.UUID{userID, otherID})
	return nil
}

func (f *fakeChat) openedFor(id uuid.UUID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, pair := range f.opened {
		if pair[0] == id || pair[1] == id {
			n++
		}
	}
	return n
}

type fakePush struct {
	mu   sync.Mutex
	sent []push.SendArgs
}

func (f *fakePush) Notify(_ context.Context, args push.SendArgs) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, args)
	return nil
}

func (f *fakePush) notices() []push.SendArgs {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]push.SendArgs(nil), f.sent...)
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	pool := setupTestDB(t)
	runner := newRunner(pool)
	rewardsModule, err := rewards.New(pool, nil, runner)
	if err != nil {
		t.Fatalf("rewards.New failed: %v", err)
	}
	pushes := &fakePush{}
	profiles, err := profile.New(pool, media.Module{}, []profile.UserForgetter{feed.Module{}, study.Module{}, chat.Module{}}, rewardsModule, telegram.Thread{}, chat.Module{}, pushes, translate.Client{}, runner)
	if err != nil {
		t.Fatalf("profile.New failed: %v", err)
	}
	chats := &fakeChat{}
	module, err := New(pool, profiles, rewardsModule, pushes, chats, runner)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	module.now = func() time.Time {
		return time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	}
	profiles.SetConnectionsService(module)

	authModule, err := auth.New(pool, &config.Config{}, nil, nil, nil, nil, nil, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("auth.New failed: %v", err)
	}

	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	profiles.Register(api)
	module.Register(api)
	return &testEnv{pool: pool, api: api, module: module, push: pushes, chats: chats, tag: "test-" + uuid.NewString()}
}

func newRunner(pool *pgxpool.Pool) *jobs.Runner {
	return jobs.NewRunner(pool, 1, time.Hour)
}

type testUser struct {
	id     uuid.UUID
	bearer string
}

func (e *testEnv) user(t *testing.T) testUser {
	t.Helper()
	ctx := context.Background()

	var id uuid.UUID
	err := e.pool.QueryRow(ctx, `
		INSERT INTO users (university_id, email, first_name, last_name, gender, bio, interests, verified_at, verified_by)
		VALUES ('umcs', $1, 'Jan', 'Kowalski', 'female', 'Bio', ARRAY[$2], NOW(), 'email') RETURNING id`,
		"connections-"+uuid.NewString()+"@example.test", e.tag).Scan(&id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM rate_limits WHERE key = $1", "connection-like:"+id.String())
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", id)
	})

	token := auth.GenerateSessionToken()
	hash := token.Hash()
	if _, err := auth.NewSessionRepository(database.New(e.pool)).CreateSession(ctx, id, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return testUser{id: id, bearer: "Authorization: Bearer " + token.String()}
}

func (e *testEnv) openTo(t *testing.T, u testUser, modes ...Mode) {
	t.Helper()
	body := map[string]any{"birthDate": "2000-01-01", "openTo": modes}
	if rec := e.api.Patch("/connections/me", u.bearer, body); rec.Code != http.StatusOK {
		t.Fatalf("save preferences: %d %s", rec.Code, rec.Body.String())
	}
}

func (e *testEnv) discover(t *testing.T, u testUser, query string) []Card {
	t.Helper()
	rec := e.api.Get("/connections/discover?sharedInterests=true&limit=20&"+query, u.bearer)
	return decode[struct{ Items []Card }](t, rec, http.StatusOK).Items
}

func (e *testEnv) act(u testUser, candidateID uuid.UUID, mode Mode, action string) *httptest.ResponseRecorder {
	return e.api.Put("/connections/candidates/"+candidateID.String(), u.bearer, map[string]any{"mode": mode, "action": action})
}

func (e *testEnv) match(t *testing.T, a, b testUser) {
	t.Helper()
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)
	decode[ActionResult](t, e.act(b, e.discover(t, b, "mode=friends")[0].CandidateID, ModeFriends, "like"), http.StatusOK)
	result := decode[ActionResult](t, e.act(a, e.discover(t, a, "mode=friends")[0].CandidateID, ModeFriends, "like"), http.StatusOK)
	if !result.Matched {
		t.Fatalf("no match: %+v", result)
	}
}

func (e *testEnv) blockPath(u testUser) string {
	return "/connections/blocks/" + u.id.String()
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("expected %d, got %d: %s", wantStatus, rec.Code, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	return v
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	body := decode[map[string]any](t, rec, wantStatus)
	if body["error"] != wantCode {
		t.Errorf(`expected {"error":%q}, got %v`, wantCode, body)
	}
}
