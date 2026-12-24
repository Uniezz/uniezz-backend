package moderation

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/chat"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/connections"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/study"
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

// fakeTargets stands in for feed and profile: every known id belongs to the
// given author.
type fakeTargets struct {
	authors map[uuid.UUID]uuid.UUID
	removed map[uuid.UUID]string
}

func (f fakeTargets) RemoveContent(ctx context.Context, targetType string, id uuid.UUID) (uuid.UUID, error) {
	authorID, _, _ := f.ReportTarget(ctx, uuid.Nil, targetType, id)
	f.removed[id] = targetType
	return authorID, nil
}

func (f fakeTargets) ReportTarget(_ context.Context, _ uuid.UUID, targetType string, id uuid.UUID) (uuid.UUID, map[string]any, error) {
	author, ok := f.authors[id]
	if !ok && (targetType == targetPost || targetType == targetComment) {
		return uuid.Nil, nil, feed.ErrNotFound
	}
	if !ok {
		return uuid.Nil, nil, study.ErrNotFound
	}
	return author, map[string]any{"content": "reported text"}, nil
}

type fakeMeetups struct {
	fakeTargets
	canceled map[uuid.UUID]bool
}

func (f fakeMeetups) CancelMeetups(_ context.Context, authorID uuid.UUID) error {
	f.canceled[authorID] = true
	return nil
}

type fakeChat struct {
	authors map[uuid.UUID]uuid.UUID
	groups  map[uuid.UUID]uuid.UUID
	removed map[uuid.UUID]string
}

func (f fakeChat) RemoveContent(_ context.Context, _ string, id uuid.UUID) (uuid.UUID, error) {
	f.removed[id] = "message"
	return f.authors[id], nil
}

func (f fakeChat) ReportTarget(_ context.Context, _ uuid.UUID, targetType string, id uuid.UUID) (uuid.UUID, map[string]any, error) {
	if targetType == targetGroup {
		owner, ok := f.groups[id]
		if !ok {
			return uuid.Nil, nil, chat.ErrNotFound
		}
		return owner, map[string]any{"name": "Group", "description": "reported description"}, nil
	}
	author, ok := f.authors[id]
	if !ok {
		return uuid.Nil, nil, chat.ErrNotFound
	}
	return author, map[string]any{"text": "reported message"}, nil
}

type fakeCandidates struct {
	users  map[uuid.UUID]uuid.UUID
	hidden map[uuid.UUID][]uuid.UUID
}

func (f fakeCandidates) ReportTarget(_ context.Context, _ uuid.UUID, _ string, candidateID uuid.UUID) (uuid.UUID, map[string]any, error) {
	userID, ok := f.users[candidateID]
	if !ok {
		return uuid.Nil, nil, connections.ErrNotFound
	}
	return userID, map[string]any{"bio": "reported bio"}, nil
}

func (f fakeCandidates) HideCandidate(_ context.Context, viewerID, userID uuid.UUID) error {
	f.hidden[viewerID] = append(f.hidden[viewerID], userID)
	return nil
}

type fakeProfiles struct {
	users map[uuid.UUID]bool
	staff map[uuid.UUID]bool
	reset map[uuid.UUID]bool
}

func (f fakeProfiles) ReportTarget(_ context.Context, _ uuid.UUID, _ string, id uuid.UUID) (uuid.UUID, map[string]any, error) {
	if !f.users[id] {
		return uuid.Nil, nil, profile.ErrNotFound
	}
	return id, map[string]any{"firstName": "Jan"}, nil
}

func (f fakeProfiles) ResetUsername(_ context.Context, id uuid.UUID) error {
	if !f.users[id] {
		return profile.ErrNotFound
	}
	if f.staff[id] {
		return profile.ErrStaff
	}
	f.reset[id] = true
	return nil
}

type sentMail struct {
	to, text string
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

func (f *fakePush) to(userID uuid.UUID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.sent {
		if a.Event == push.EventModeration && slices.Contains(a.RecipientIDs, userID) {
			n++
		}
	}
	return n
}

type fakeMail struct {
	sent *[]sentMail
}

func (f fakeMail) SendText(_ context.Context, to, _, text string) error {
	*f.sent = append(*f.sent, sentMail{to: to, text: text})
	return nil
}

type testEnv struct {
	pool       *pgxpool.Pool
	api        humatest.TestAPI
	targets    fakeTargets
	meetups    fakeMeetups
	users      fakeProfiles
	candidates fakeCandidates
	messages   fakeChat
	mail       fakeMail
	push       *fakePush
	media      *fakeMedia
	module     Module
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	pool := setupTestDB(t)
	removed := map[uuid.UUID]string{}
	e := &testEnv{
		pool:       pool,
		targets:    fakeTargets{authors: map[uuid.UUID]uuid.UUID{}, removed: removed},
		users:      fakeProfiles{users: map[uuid.UUID]bool{}, staff: map[uuid.UUID]bool{}, reset: map[uuid.UUID]bool{}},
		candidates: fakeCandidates{users: map[uuid.UUID]uuid.UUID{}, hidden: map[uuid.UUID][]uuid.UUID{}},
		messages:   fakeChat{authors: map[uuid.UUID]uuid.UUID{}, groups: map[uuid.UUID]uuid.UUID{}, removed: removed},
		mail:       fakeMail{sent: &[]sentMail{}},
		push:       &fakePush{},
		media:      &fakeMedia{pool: pool, deleted: map[uuid.UUID]bool{}},
	}
	e.meetups = fakeMeetups{fakeTargets: e.targets, canceled: map[uuid.UUID]bool{}}
	authModule, err := auth.New(pool, &config.Config{}, nil, nil, nil, nil, nil, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("auth.New failed: %v", err)
	}

	m, err := New(pool, e.targets, e.users, e.candidates, e.targets, e.messages, e.targets, e.meetups, authModule, e.mail, e.push, e.media, nil, jobs.NewRunner(pool, 1, time.Minute))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	m.Register(api)
	e.api = api
	e.module = m
	return e
}

type testUser struct {
	id     uuid.UUID
	bearer string
}

func (e *testEnv) user(t *testing.T) testUser {
	t.Helper()
	ctx := context.Background()

	var id uuid.UUID
	err := e.pool.QueryRow(ctx, "INSERT INTO users (university_id, email, verified_at, verified_by) VALUES ('umcs', $1, NOW(), 'email') RETURNING id",
		"moderation-"+uuid.NewString()+"@example.test").Scan(&id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM reports WHERE reporter_id = $1 OR target_author_id = $1", id)
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM moderation_actions WHERE actor_id = $1 OR target_id = $1", id)
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM rate_limits WHERE key = $1", "report:"+id.String())
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM jobs WHERE kind = $1 AND payload->>'userId' = $2", SendStatementArgs{}.Kind(), id.String())
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM jobs WHERE kind = $1 AND payload->>'reporterId' = $2", AnnounceReportArgs{}.Kind(), id.String())
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", id)
	})
	e.users.users[id] = true

	token := auth.GenerateSessionToken()
	hash := token.Hash()
	if _, err := auth.NewSessionRepository(database.New(e.pool)).CreateSession(ctx, id, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return testUser{id: id, bearer: "Authorization: Bearer " + token.String()}
}

func (e *testEnv) staff(t *testing.T, role auth.Role) testUser {
	t.Helper()
	u := e.user(t)
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", u.id, role); err != nil {
		t.Fatalf("grant %s: %v", role, err)
	}
	e.users.staff[u.id] = true
	return u
}

func (e *testEnv) contentBy(author testUser) uuid.UUID {
	id := uuid.New()
	e.targets.authors[id] = author.id
	return id
}

func report(targetType string, id uuid.UUID) map[string]any {
	return map[string]any{"targetType": targetType, "targetId": id, "reason": "spam", "details": " <b>Buy</b> now "}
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
	body := decode[map[string]string](t, rec, wantStatus)
	if body["error"] != wantCode {
		t.Errorf(`expected {"error":%q}, got %v`, wantCode, body)
	}
}

func TestCreateReport(t *testing.T) {
	e := newTestEnv(t)
	reporter := e.user(t)
	author := e.user(t)
	post := e.contentBy(author)

	got := decode[Report](t, e.api.Post("/reports", reporter.bearer, report("post", post)), 201)
	if got.Status != "pending" || got.TargetID != post || got.Details == nil || *got.Details != "Buy now" {
		t.Errorf("report = %+v", got)
	}

	var snapshot map[string]any
	var targetAuthor uuid.UUID
	err := e.pool.QueryRow(context.Background(), "SELECT snapshot, target_author_id FROM reports WHERE id = $1", got.ID).Scan(&snapshot, &targetAuthor)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot["content"] != "reported text" || targetAuthor != author.id {
		t.Errorf("stored snapshot = %v author = %s", snapshot, targetAuthor)
	}

	var announced []string
	rows, err := e.pool.Query(context.Background(), "SELECT payload->>'targetType' FROM jobs WHERE kind = $1 AND payload->>'reporterId' = $2", AnnounceReportArgs{}.Kind(), reporter.id.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var targetType string
		if err := rows.Scan(&targetType); err != nil {
			t.Fatal(err)
		}
		announced = append(announced, targetType)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(announced, []string{"post"}) {
		t.Errorf("announced = %v, want one post report", announced)
	}

	expectError(t, e.api.Post("/reports", reporter.bearer, report("post", post)), 409, "already_reported")
	expectError(t, e.api.Post("/reports", author.bearer, report("post", post)), 400, "self_report")
	expectError(t, e.api.Post("/reports", reporter.bearer, report("user", reporter.id)), 400, "self_report")
	expectError(t, e.api.Post("/reports", reporter.bearer, report("comment", uuid.New())), 404, "not_found")
	expectError(t, e.api.Post("/reports", reporter.bearer, report("user", uuid.New())), 404, "not_found")
	expectError(t, e.api.Post("/reports", reporter.bearer, map[string]any{"targetType": "post", "targetId": post, "reason": "boring"}), 400, "invalid_input")
	decode[Report](t, e.api.Post("/reports", reporter.bearer, report("user", author.id)), 201)
	for _, targetType := range []string{"course_comment", "professor_review", "dorm_review"} {
		if got := decode[Report](t, e.api.Post("/reports", reporter.bearer, report(targetType, e.contentBy(author))), 201); string(got.TargetType) != targetType {
			t.Errorf("targetType = %q, want %q", got.TargetType, targetType)
		}
	}
	expectError(t, e.api.Post("/reports", report("user", author.id)), 401, "unauthorized")
}

func TestCandidateReportHidesOnlyWhenStored(t *testing.T) {
	e := newTestEnv(t)
	reporter := e.user(t)
	other := e.user(t)
	candidate := uuid.New()
	e.candidates.users[candidate] = other.id
	own := uuid.New()
	e.candidates.users[own] = reporter.id

	decode[Report](t, e.api.Post("/reports", reporter.bearer, report("candidate", candidate)), 201)
	expectError(t, e.api.Post("/reports", reporter.bearer, report("candidate", candidate)), 409, "already_reported")
	expectError(t, e.api.Post("/reports", reporter.bearer, report("candidate", own)), 400, "self_report")
	expectError(t, e.api.Post("/reports", reporter.bearer, report("candidate", uuid.New())), 404, "not_found")

	if got := e.candidates.hidden[reporter.id]; len(got) != 1 || got[0] != other.id {
		t.Errorf("hidden = %v, want only %s", got, other.id)
	}
}

// awayFromHourBoundary keeps a limit test inside one fixed rate-limit window.
func awayFromHourBoundary(t *testing.T) {
	t.Helper()
	if left := time.Until(time.Now().Truncate(time.Hour).Add(time.Hour)); left < 10*time.Second {
		time.Sleep(left + time.Second)
	}
}

func TestReportLimits(t *testing.T) {
	awayFromHourBoundary(t)
	e := newTestEnv(t)
	author := e.user(t)

	t.Run("concurrent reports from one user pass the limit five times", func(t *testing.T) {
		reporter := e.user(t)
		targets := make([]uuid.UUID, 10)
		for i := range targets {
			targets[i] = e.contentBy(author)
		}

		codes := make(chan int, len(targets))
		var wg sync.WaitGroup
		for _, id := range targets {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes <- e.api.Post("/reports", reporter.bearer, report("post", id)).Code
			}()
		}
		wg.Wait()
		close(codes)

		counts := map[int]int{}
		for code := range codes {
			counts[code]++
		}
		if counts[201] != reportLimit || counts[429] != len(targets)-reportLimit {
			t.Errorf("statuses = %v, want %d created and the rest 429", counts, reportLimit)
		}
	})

	t.Run("concurrent duplicates create one report", func(t *testing.T) {
		reporter := e.user(t)
		post := e.contentBy(author)

		codes := make(chan int, 4)
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes <- e.api.Post("/reports", reporter.bearer, report("post", post)).Code
			}()
		}
		wg.Wait()
		close(codes)

		counts := map[int]int{}
		for code := range codes {
			counts[code]++
		}
		if counts[201] != 1 || counts[409] != 3 {
			t.Errorf("statuses = %v, want one 201 and three 409", counts)
		}
	})

	t.Run("concurrent duplicates do not use the quota", func(t *testing.T) {
		reporter := e.user(t)
		post := e.contentBy(author)
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				e.api.Post("/reports", reporter.bearer, report("post", post))
			}()
		}
		wg.Wait()
		for range reportLimit - 1 {
			decode[Report](t, e.api.Post("/reports", reporter.bearer, report("post", e.contentBy(author))), 201)
		}
	})

	t.Run("a rejected duplicate does not use the quota", func(t *testing.T) {
		reporter := e.user(t)
		post := e.contentBy(author)
		decode[Report](t, e.api.Post("/reports", reporter.bearer, report("post", post)), 201)
		for range 3 {
			expectError(t, e.api.Post("/reports", reporter.bearer, report("post", post)), 409, "already_reported")
		}
		for range reportLimit - 1 {
			decode[Report](t, e.api.Post("/reports", reporter.bearer, report("post", e.contentBy(author))), 201)
		}
	})
}

func TestChatMessageReport(t *testing.T) {
	e := newTestEnv(t)
	reporter := e.user(t)
	author := e.user(t)
	message := uuid.New()
	e.messages.authors[message] = author.id

	got := decode[Report](t, e.api.Post("/reports", reporter.bearer, report("message", message)), 201)
	if got.TargetType != "message" || got.TargetID != message {
		t.Errorf("report = %+v", got)
	}

	var snapshot map[string]any
	var targetAuthor uuid.UUID
	err := e.pool.QueryRow(context.Background(), "SELECT snapshot, target_author_id FROM reports WHERE id = $1", got.ID).Scan(&snapshot, &targetAuthor)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot["text"] != "reported message" || targetAuthor != author.id {
		t.Errorf("stored snapshot = %v author = %s", snapshot, targetAuthor)
	}

	expectError(t, e.api.Post("/reports", reporter.bearer, report("message", uuid.New())), 404, "not_found")
	expectError(t, e.api.Post("/reports", author.bearer, report("message", message)), 400, "self_report")
}

func TestGroupReport(t *testing.T) {
	e := newTestEnv(t)
	reporter := e.user(t)
	owner := e.user(t)
	group := uuid.New()
	e.messages.groups[group] = owner.id

	got := decode[Report](t, e.api.Post("/reports", reporter.bearer, report("group", group)), 201)
	if got.TargetType != "group" || got.TargetID != group {
		t.Errorf("report = %+v", got)
	}

	var snapshot map[string]any
	var targetAuthor uuid.UUID
	err := e.pool.QueryRow(context.Background(), "SELECT snapshot, target_author_id FROM reports WHERE id = $1", got.ID).Scan(&snapshot, &targetAuthor)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot["description"] != "reported description" || targetAuthor != owner.id {
		t.Errorf("stored snapshot = %v author = %s", snapshot, targetAuthor)
	}

	expectError(t, e.api.Post("/reports", reporter.bearer, report("group", uuid.New())), 404, "not_found")
	expectError(t, e.api.Post("/reports", owner.bearer, report("group", group)), 400, "self_report")
}
