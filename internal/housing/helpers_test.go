package housing

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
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
	university string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := setupTestDB(t)
	authModule, err := auth.New(pool, &config.Config{}, nil, nil, nil)
	if err != nil {
		t.Fatalf("auth.New failed: %v", err)
	}
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	module, err := New(pool)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	module.Register(api)
	e := &testEnv{pool: pool, api: api, module: module}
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
		"INSERT INTO users (university_id, email, first_name, last_name) VALUES ('umcs', $1, 'Jan', 'Kowalski') RETURNING id",
		"housing-"+uuid.NewString()+"@example.test").Scan(&id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM dorm_reviews WHERE author_id = $1",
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
