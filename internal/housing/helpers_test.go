package housing

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/apify"
	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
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
	pool       *pgxpool.Pool
	api        humatest.TestAPI
	module     Module
	media      *fakeMedia
	places     *fakePlaces
	moderators *fakeAnnouncer
	words      *fakeTranslator
	push       *fakePush
	university string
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
	fake := &fakeMedia{pool: pool}
	moderators := &fakeAnnouncer{}
	places := &fakePlaces{enabled: true, places: map[string]apify.Place{}}
	words := &fakeTranslator{}
	pushes := &fakePush{}
	runner := jobs.NewRunner(pool, 1, time.Hour)
	rewardsModule, err := rewards.New(pool, nil, runner)
	if err != nil {
		t.Fatalf("rewards.New failed: %v", err)
	}
	module, err := New(pool, fake, places, moderators, words, rewardsModule, pushes, runner)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	module.Register(api)
	e := &testEnv{pool: pool, api: api, module: module, media: fake, places: places, moderators: moderators, words: words, push: pushes}
	e.university = e.newUniversity(t)
	return e
}

func (e *testEnv) newUniversity(t *testing.T) string {
	t.Helper()
	id := "t-" + uuid.NewString()[:8]
	_, err := e.pool.Exec(context.Background(),
		"INSERT INTO universities (id, name, auth_type, position) VALUES ($1, 'Uczelnia Testowa', 'OTP', 1000)", id)
	if err != nil {
		t.Fatalf("create university: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM universities WHERE id = $1", id)
	})
	return id
}

type student struct {
	id     uuid.UUID
	bearer string
}

func (e *testEnv) student(t *testing.T) student {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	err := e.pool.QueryRow(ctx,
		"INSERT INTO users (university_id, email, first_name, last_name, verified_at, verified_by) VALUES ('umcs', $1, 'Jan', 'Kowalski', NOW(), 'email') RETURNING id",
		"housing-"+uuid.NewString()+"@example.test").Scan(&id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM jobs WHERE kind = 'housing.translate-dorm-review.v1' AND payload->>'reviewId' IN (SELECT id::text FROM dorm_reviews WHERE author_id = $1)",
			"DELETE FROM dorm_reviews WHERE author_id = $1",
			"DELETE FROM dorm_photos WHERE uploaded_by = $1",
			"DELETE FROM media WHERE owner_user_id = $1",
			"DELETE FROM user_roles WHERE user_id = $1",
			"DELETE FROM users WHERE id = $1",
		} {
			_, _ = e.pool.Exec(context.Background(), query, id)
		}
	})

	token := auth.GenerateSessionToken()
	hash := token.Hash()
	if _, err := auth.NewSessionRepository(database.New(e.pool)).CreateSession(ctx, id, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return student{id: id, bearer: "Authorization: Bearer " + token.String()}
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

func (e *testEnv) moderator(t *testing.T) student {
	t.Helper()
	s := e.student(t)
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", s.id, auth.RoleModerator); err != nil {
		t.Fatalf("grant moderator: %v", err)
	}
	return s
}

func (e *testEnv) dorm(t *testing.T, staff student, overrides map[string]any) Dorm {
	t.Helper()
	body := map[string]any{
		"name":          "DS Test " + uuid.NewString()[:8],
		"universityIds": []string{e.university},
	}
	for k, v := range overrides {
		if v == nil {
			delete(body, k)
			continue
		}
		body[k] = v
	}
	dorm := decode[Dorm](t, e.api.Post("/housing/dorms", staff.bearer, body), 201)
	e.cleanupDorm(t, dorm.ID)
	return dorm
}

func (e *testEnv) cleanupDorm(t *testing.T, id uuid.UUID) {
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM dorms WHERE id = $1", id)
	})
}

type itemPage[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("expected %d, got %d: %s", wantStatus, rec.Code, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, rec.Body.String())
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

func (e *testEnv) upload(t *testing.T, owner uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := e.pool.Exec(context.Background(), `
		INSERT INTO media (id, owner_user_id, kind, object_key, content_type, size_bytes)
		VALUES ($1, $2, 'dorm', $3, 'image/jpeg', 10)`, id, owner, "dorms/"+id.String()+".jpg")
	if err != nil {
		t.Fatalf("insert media: %v", err)
	}
	return id
}

func (e *testEnv) jobCount(t *testing.T, kind string, dormID uuid.UUID) int {
	t.Helper()
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM jobs WHERE kind = $1 AND payload->>'dormId' = $2", kind, dormID.String())
	})
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM jobs WHERE kind = $1 AND payload->>'dormId' = $2", kind, dormID.String()).Scan(&n); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	return n
}

type fakeMedia struct {
	pool    *pgxpool.Pool
	mu      sync.Mutex
	deleted []uuid.UUID
	broken  map[string]bool
}

func (f *fakeMedia) Import(ctx context.Context, ownerUserID uuid.UUID, kind media.Kind, sourceURL string) (uuid.UUID, error) {
	f.mu.Lock()
	broken := f.broken[sourceURL]
	f.mu.Unlock()
	if broken {
		return uuid.Nil, errors.New("download media: status 404")
	}
	id := uuid.New()
	_, err := f.pool.Exec(ctx, `
		INSERT INTO media (id, owner_user_id, kind, object_key, content_type, size_bytes, status)
		VALUES ($1, $2, $3, $4, 'image/jpeg', 10, 'ready')`, id, ownerUserID, kind, "dorms/"+id.String()+".jpg")
	return id, err
}

func (f *fakeMedia) CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error {
	var found bool
	err := f.pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM media WHERE id = $1 AND owner_user_id = $2 AND kind = $3 AND status = 'pending')",
		mediaID, ownerUserID, kind).Scan(&found)
	if err != nil {
		return err
	}
	if !found {
		return media.ErrNotFound
	}
	return nil
}

func (f *fakeMedia) MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error {
	tag, err := database.New(f.pool).Conn(ctx).Exec(ctx,
		"UPDATE media SET status = 'ready' WHERE id = $1 AND owner_user_id = $2 AND kind = $3 AND status = 'pending'",
		mediaID, ownerUserID, kind)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return media.ErrNotFound
	}
	return nil
}

func (f *fakeMedia) MarkDeleting(ctx context.Context, mediaID uuid.UUID) error {
	tag, err := database.New(f.pool).Conn(ctx).Exec(ctx, "UPDATE media SET status = 'deleting' WHERE id = $1", mediaID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return media.ErrNotFound
	}
	return nil
}

func (f *fakeMedia) Delete(ctx context.Context, mediaID uuid.UUID) error {
	if _, err := f.pool.Exec(ctx, "DELETE FROM media WHERE id = $1 AND status = 'deleting'", mediaID); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, mediaID)
	return nil
}

func (f *fakeMedia) URLOf(_ context.Context, ref media.Ref) (string, error) {
	return "https://media.test/" + ref.ObjectKey, nil
}

func (f *fakeMedia) URLOrNil(ctx context.Context, ref *media.Ref) *string {
	if ref == nil {
		return nil
	}
	url, _ := f.URLOf(ctx, *ref)
	return &url
}

type fakeAnnouncer struct {
	mu    sync.Mutex
	texts []string
	err   error
}

func (f *fakeAnnouncer) Send(_ context.Context, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.texts = append(f.texts, text)
	return nil
}

func (f *fakeAnnouncer) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}

type fakePlaces struct {
	mu      sync.Mutex
	enabled bool
	places  map[string]apify.Place
	calls   int
}

func (f *fakePlaces) Enabled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.enabled
}

func (f *fakePlaces) Place(_ context.Context, mapsURL string) (apify.Place, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	place, ok := f.places[mapsURL]
	if !ok {
		return apify.Place{}, apify.ErrPlaceNotFound
	}
	return place, nil
}

func (f *fakePlaces) set(mapsURL string, place apify.Place) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.places[mapsURL] = place
}

type translateCall struct {
	Texts  []string
	Source string
	Target translate.Language
}

// fakeTranslator prefixes each text with its target language, so a test can
// tell which translation it reads.
type fakeTranslator struct {
	mu     sync.Mutex
	calls  []translateCall
	failOn translate.Language
}

func (f *fakeTranslator) Enabled() bool { return true }

func (f *fakeTranslator) Translate(_ context.Context, texts []string, source string, target translate.Language) ([]string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, translateCall{Texts: texts, Source: source, Target: target})
	if target == f.failOn {
		return nil, "", errors.New("google is down")
	}
	out := make([]string, len(texts))
	for i, s := range texts {
		out[i] = "[" + string(target) + "] " + s
	}
	return out, source, nil
}

func (f *fakeTranslator) targets() []translate.Language {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]translate.Language, 0, len(f.calls))
	for _, c := range f.calls {
		out = append(out, c.Target)
	}
	return out
}

type fakePush struct {
	sent []push.SendArgs
}

func (f *fakePush) Notify(_ context.Context, args push.SendArgs) error {
	f.sent = append(f.sent, args)
	return nil
}
