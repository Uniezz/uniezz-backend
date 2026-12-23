package meetups

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/push"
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

type fakeProfiles struct{}

func (fakeProfiles) Summaries(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]profile.ProfileSummary, error) {
	out := make(map[uuid.UUID]profile.ProfileSummary, len(ids))
	for _, id := range ids {
		out[id] = profile.ProfileSummary{ID: id, Roles: []auth.Role{}}
	}
	return out, nil
}

const (
	chatJoin    = "join"
	chatLeave   = "leave"
	chatArchive = "archive"
)

type chatCall struct {
	kind     string
	meetupID uuid.UUID
	userID   uuid.UUID
}

type fakeChat struct {
	mu    sync.Mutex
	calls []chatCall
}

func (f *fakeChat) JoinMeetupChat(_ context.Context, meetupID uuid.UUID, _ string, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, chatCall{kind: chatJoin, meetupID: meetupID, userID: userID})
	return nil
}

func (f *fakeChat) LeaveMeetupChat(_ context.Context, meetupID, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, chatCall{kind: chatLeave, meetupID: meetupID, userID: userID})
	return nil
}

func (f *fakeChat) ArchiveMeetupChat(_ context.Context, meetupID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, chatCall{kind: chatArchive, meetupID: meetupID})
	return nil
}

func (f *fakeChat) MeetupChat(_ context.Context, meetupID uuid.UUID) (*uuid.UUID, error) {
	return &meetupID, nil
}

func (f *fakeChat) callsFor(meetupID uuid.UUID) []chatCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []chatCall
	for _, c := range f.calls {
		if c.meetupID == meetupID {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeChat) count(meetupID, userID uuid.UUID, kind string) int {
	n := 0
	for _, c := range f.callsFor(meetupID) {
		if c.kind == kind && c.userID == userID {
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

func (f *fakePush) recipients(meetupID uuid.UUID, event push.Event) []uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []uuid.UUID
	for _, args := range f.sent {
		if args.Event == event && *args.MeetupID == meetupID {
			out = append(out, args.RecipientIDs...)
		}
	}
	return out
}

type fakeAnnouncer struct{}

func (fakeAnnouncer) Send(context.Context, string) error { return nil }

type testEnv struct {
	pool   *pgxpool.Pool
	api    humatest.TestAPI
	chat   *fakeChat
	push   *fakePush
	module Module
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := setupTestDB(t)
	authModule, err := auth.New(pool, &config.Config{}, nil, nil, nil, nil, nil, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("auth.New failed: %v", err)
	}
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	chat, pushes := &fakeChat{}, &fakePush{}
	module, err := New(pool, fakeProfiles{}, chat, pushes, fakeAnnouncer{}, jobs.NewRunner(pool, 1, time.Hour))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	module.Register(api)
	return &testEnv{pool: pool, api: api, chat: chat, push: pushes, module: module}
}

type student struct {
	id     uuid.UUID
	bearer string
}

// student creates a verified student; a nil birth date leaves it unset.
func (e *testEnv) student(t *testing.T, birthDate *time.Time) student {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	err := e.pool.QueryRow(ctx,
		"INSERT INTO users (university_id, email, first_name, last_name, verified_at, verified_by) VALUES ('umcs', $1, 'Jan', 'Kowalski', NOW(), 'email') RETURNING id",
		"meetups-"+uuid.NewString()+"@example.test").Scan(&id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM jobs WHERE kind = 'meetups.announce-meetup.v1' AND payload->>'meetupId' IN (SELECT id::text FROM meetups WHERE author_id = $1)",
			"DELETE FROM meetups WHERE author_id = $1",
			"DELETE FROM rate_limits WHERE key = 'meetup-create:' || $1::text",
			"DELETE FROM rate_limits WHERE key = 'meetup-request:' || $1::text",
			"DELETE FROM user_roles WHERE user_id = $1",
			"DELETE FROM users WHERE id = $1",
		} {
			_, _ = e.pool.Exec(context.Background(), query, id)
		}
	})
	if birthDate != nil {
		if _, err := e.pool.Exec(ctx, "INSERT INTO connection_profiles (user_id, birth_date) VALUES ($1, $2)", id, *birthDate); err != nil {
			t.Fatalf("set birth date: %v", err)
		}
	}

	token := auth.GenerateSessionToken()
	hash := token.Hash()
	if _, err := auth.NewSessionRepository(database.New(e.pool)).CreateSession(ctx, id, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return student{id: id, bearer: "Authorization: Bearer " + token.String()}
}

func (e *testEnv) adult(t *testing.T) student {
	t.Helper()
	birth := time.Now().AddDate(-20, 0, 0)
	return e.student(t, &birth)
}

func (e *testEnv) block(t *testing.T, blocker, blocked uuid.UUID) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)", blocker, blocked); err != nil {
		t.Fatalf("block: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM blocks WHERE blocker_id = $1 AND blocked_id = $2", blocker, blocked)
	})
}

func meetupBody(lat, lng float64) map[string]any {
	return map[string]any{
		"goal":            "Kawa po zajęciach",
		"place":           "Costa Coffee, Krakowskie Przedmieście 5",
		"latitude":        lat,
		"longitude":       lng,
		"startsAt":        time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
		"durationMinutes": 90,
		"capacity":        3,
	}
}

func (e *testEnv) createMeetup(t *testing.T, s student, body map[string]any) Meetup {
	t.Helper()
	return decode[Meetup](t, e.api.Post("/meetups", s.bearer, body), 201)
}

func participationPath(meetupID uuid.UUID) string {
	return "/meetups/" + meetupID.String() + "/participation"
}

func participantPath(meetupID, userID uuid.UUID) string {
	return "/meetups/" + meetupID.String() + "/participants/" + userID.String()
}

func requestPath(meetupID, userID uuid.UUID) string {
	return "/meetups/" + meetupID.String() + "/requests/" + userID.String()
}

func (e *testEnv) ask(t *testing.T, s student, meetupID uuid.UUID) Meetup {
	t.Helper()
	return decode[Meetup](t, e.api.Put(participationPath(meetupID), s.bearer), 200)
}

func (e *testEnv) join(t *testing.T, author, s student, meetupID uuid.UUID) {
	t.Helper()
	e.ask(t, s, meetupID)
	decode[Meetup](t, e.api.Put(participantPath(meetupID, s.id), author.bearer), 200)
}

func (e *testEnv) meetup(t *testing.T, s student, meetupID uuid.UUID) Meetup {
	t.Helper()
	return decode[Meetup](t, e.api.Get("/meetups/"+meetupID.String(), s.bearer), 200)
}

func (e *testEnv) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

func noContent(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != 204 {
		t.Fatalf("status %d, want 204: %s", rec.Code, rec.Body.String())
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	body := decode[map[string]any](t, rec, wantStatus)
	if body["error"] != wantCode {
		t.Errorf(`expected {"error":%q}, got %s`, wantCode, rec.Body.String())
	}
}
