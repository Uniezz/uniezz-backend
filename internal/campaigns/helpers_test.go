package campaigns

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/media"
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

type fakeMedia struct {
	mediaService
}

func (fakeMedia) URLOf(_ context.Context, ref media.Ref) (string, error) {
	return "https://media.test/" + ref.ObjectKey, nil
}

func (fakeMedia) URLOrNil(_ context.Context, ref *media.Ref) *string {
	if ref == nil {
		return nil
	}
	url := "https://media.test/" + ref.ObjectKey
	return &url
}

type fakeMail struct {
	mu       sync.Mutex
	disabled bool
	sent     []mail.CampaignEmail
	keys     []string
	event    mail.WebhookEvent
}

func (f *fakeMail) Enabled() bool { return !f.disabled }

func (f *fakeMail) SendBatch(_ context.Context, emails []mail.CampaignEmail, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, emails...)
	f.keys = append(f.keys, key)
	return nil
}

func (f *fakeMail) ParseWebhook(_ []byte, signature mail.WebhookSignature) (mail.WebhookEvent, error) {
	if signature.Signature != "good" {
		return mail.WebhookEvent{}, mail.ErrInvalidWebhook
	}
	return f.event, nil
}

type testEnv struct {
	pool       *pgxpool.Pool
	api        humatest.TestAPI
	mail       *fakeMail
	module     Module
	university string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	pool := setupTestDB(t)
	runner := jobs.NewRunner(pool, 1, time.Hour)
	pushModule, err := push.New(pool, fakeMedia{}, "", runner)
	if err != nil {
		t.Fatalf("push.New failed: %v", err)
	}
	e := &testEnv{pool: pool, mail: &fakeMail{}, university: "camp-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]}
	e.module, err = New(pool, &config.Config{AppWebURL: "https://web.test", BackendPublicURL: "https://api.test"}, pushModule, e.mail, fakeMedia{}, runner)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	e.exec(t, "INSERT INTO universities (id, name, auth_type, position) VALUES ($1, 'Uczelnia Testowa', 'OTP', 1000)", e.university)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM universities WHERE id = $1", e.university) })

	authModule, err := auth.New(pool, &config.Config{}, nil, nil, nil, nil, nil, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("auth.New failed: %v", err)
	}
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	pushModule.Register(api)
	e.module.Register(api)
	e.api = api
	return e
}

func (e *testEnv) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

type testUser struct {
	id     uuid.UUID
	email  string
	bearer string
}

func (e *testEnv) user(t *testing.T, language string) testUser {
	t.Helper()
	ctx := context.Background()
	u := testUser{email: "campaigns-" + uuid.NewString() + "@example.test"}
	err := e.pool.QueryRow(ctx, `
		INSERT INTO users (university_id, email, first_name, language, verified_at, verified_by)
		VALUES ($1, $2, 'Jan', $3, NOW(), 'email') RETURNING id`, e.university, u.email, language).Scan(&u.id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", u.id) })
	token := auth.GenerateSessionToken()
	hash := token.Hash()
	if _, err := auth.NewSessionRepository(database.New(e.pool)).CreateSession(ctx, u.id, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create session: %v", err)
	}
	u.bearer = "Authorization: Bearer " + token.String()
	return u
}

func (e *testEnv) admin(t *testing.T) testUser {
	t.Helper()
	u := e.user(t, "pl")
	e.exec(t, "INSERT INTO user_roles (user_id, role) VALUES ($1, 'admin')", u.id)
	return u
}

func (e *testEnv) device(t *testing.T, u testUser) {
	t.Helper()
	rec := e.api.Put("/push/tokens/me", u.bearer, map[string]any{"token": "ExponentPushToken[" + uuid.NewString()[:22] + "]"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("register token: %d %s", rec.Code, rec.Body)
	}
}

func (e *testEnv) create(t *testing.T, admin testUser, overrides map[string]any) Campaign {
	t.Helper()
	body := map[string]any{
		"push": true, "email": true, "universityIds": []string{e.university}, "link": "https://uniezz.pl/rewards",
		"texts": map[string]any{
			"pl": map[string]any{"title": "Nowości", "text": "Pierwszy akapit\nDrugi"},
			"en": map[string]any{"title": "News", "text": "Hello"},
		},
	}
	for k, v := range overrides {
		body[k] = v
	}
	c := decode[Campaign](t, e.api.Post("/campaigns", admin.bearer, body), http.StatusCreated)
	t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), "DELETE FROM campaigns WHERE id = $1", c.ID) })
	return c
}

// send starts every due campaign and runs the batches of this one.
func (e *testEnv) send(t *testing.T, id uuid.UUID) {
	t.Helper()
	if err := e.module.startDue(context.Background(), StartDueArgs{}); err != nil {
		t.Fatalf("start: %v", err)
	}
	for _, args := range jobsOf[SendBatchArgs](t, e, "payload->>'campaignId' = $2", id.String()) {
		if err := e.module.sendBatch(context.Background(), args); err != nil {
			t.Fatalf("send batch: %v", err)
		}
	}
}

func jobsOf[T jobs.Args](t *testing.T, e *testEnv, where string, arg any) []T {
	t.Helper()
	var zero T
	rows, err := e.pool.Query(context.Background(), "SELECT payload FROM jobs WHERE kind = $1 AND "+where, zero.Kind(), arg)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var payload []byte
		var args T
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(payload, &args); err != nil {
			t.Fatal(err)
		}
		out = append(out, args)
	}
	return out
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("expected %d, got %d: %s", wantStatus, rec.Code, rec.Body.String())
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("expected %d, got %d: %s", wantStatus, rec.Code, rec.Body.String())
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error != wantCode {
		t.Errorf("error = %q (%v), want %q", body.Error, err, wantCode)
	}
}
