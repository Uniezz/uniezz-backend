package profile

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// fakeMedia keeps media rows in the real table, so the avatar foreign key holds,
// and skips object storage.
type fakeMedia struct {
	pool      *pgxpool.Pool
	deleted   []uuid.UUID
	imported  []string
	importErr error
	onImport  func()
}

func (f *fakeMedia) Claim(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error {
	if err := f.CheckUpload(ctx, mediaID, ownerUserID, kind); err != nil {
		return err
	}
	return f.MarkReady(ctx, mediaID, ownerUserID, kind)
}

func (f *fakeMedia) CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error {
	var found bool
	err := f.pool.QueryRow(ctx, `
        SELECT EXISTS (
            SELECT 1 FROM media
            WHERE id = $1 AND owner_user_id = $2 AND kind = $3 AND status = 'pending'
        )
    `, mediaID, ownerUserID, kind).Scan(&found)
	if err != nil {
		return err
	}
	if !found {
		return media.ErrNotFound
	}
	return nil
}

func (f *fakeMedia) IsPendingGIF(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) (bool, error) {
	if err := f.CheckUpload(ctx, mediaID, ownerUserID, kind); err != nil {
		return false, err
	}
	var gif bool
	err := f.pool.QueryRow(ctx, "SELECT content_type = 'image/gif' FROM media WHERE id = $1", mediaID).Scan(&gif)
	return gif, err
}

func (f *fakeMedia) MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error {
	result, err := database.New(f.pool).Conn(ctx).Exec(ctx,
		"UPDATE media SET status = 'ready' WHERE id = $1 AND owner_user_id = $2 AND kind = $3 AND status = 'pending'",
		mediaID, ownerUserID, kind)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return media.ErrNotFound
	}
	return nil
}

func (f *fakeMedia) URLOf(_ context.Context, ref media.Ref) (string, error) {
	return "https://media.test/" + ref.ObjectKey, nil
}

func (f *fakeMedia) URLOrNil(_ context.Context, ref *media.Ref) *string {
	if ref == nil {
		return nil
	}
	url := "https://media.test/" + ref.ObjectKey
	return &url
}

func avatarURL(mediaID uuid.UUID) string {
	return "https://media.test/avatars/" + mediaID.String() + ".jpg"
}

func bannerURL(mediaID uuid.UUID) string {
	return "https://media.test/banners/" + mediaID.String() + ".jpg"
}

func (f *fakeMedia) MarkDeleting(ctx context.Context, mediaID uuid.UUID) error {
	result, err := database.New(f.pool).Conn(ctx).Exec(ctx, "UPDATE media SET status = 'deleting' WHERE id = $1 AND status = 'ready'", mediaID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return media.ErrNotFound
	}
	return nil
}

func (f *fakeMedia) Delete(ctx context.Context, mediaID uuid.UUID) error {
	f.deleted = append(f.deleted, mediaID)
	_, err := f.pool.Exec(ctx, "DELETE FROM media WHERE id = $1 AND status = 'deleting'", mediaID)
	return err
}

func (f *fakeMedia) Import(ctx context.Context, ownerUserID uuid.UUID, kind media.Kind, sourceURL string) (uuid.UUID, error) {
	f.imported = append(f.imported, sourceURL)
	if f.importErr != nil {
		return uuid.Nil, f.importErr
	}
	id := insertMedia(ctx, f.pool, ownerUserID, "ready")
	if f.onImport != nil {
		f.onImport()
	}
	return id, nil
}

func (f *fakeMedia) ForgetUser(ctx context.Context, userID uuid.UUID) error {
	_, err := f.pool.Exec(ctx, "DELETE FROM media WHERE owner_user_id = $1", userID)
	return err
}

type fakeForgetter struct {
	mu      sync.Mutex
	forgot  []uuid.UUID
	failFor map[uuid.UUID]error
}

func (f *fakeForgetter) ForgetUser(_ context.Context, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failFor[userID]; err != nil {
		return err
	}
	f.forgot = append(f.forgot, userID)
	return nil
}

func (f *fakeForgetter) forgotten(userID uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range f.forgot {
		if id == userID {
			return true
		}
	}
	return false
}

type fakeConnectionPreferences struct {
	pool *pgxpool.Pool
}

func (f *fakeConnectionPreferences) UpdateConnectionPreferences(
	ctx context.Context, userID uuid.UUID, change ConnectionPreferencesChange,
) (int, error) {
	var openTo []string
	if change.OpenTo != nil {
		openTo = *change.OpenTo
	}
	const query = `
		INSERT INTO connection_profiles (user_id, birth_date, open_to, intent)
		VALUES (
			$1,
			CASE WHEN $2 THEN $3::date ELSE NULL END,
			COALESCE($4::text[], '{}'::text[]),
			CASE WHEN $5 THEN NULLIF($6, '') ELSE NULL END
		)
		ON CONFLICT (user_id) DO UPDATE
		SET birth_date = CASE WHEN $2 THEN $3::date ELSE connection_profiles.birth_date END,
			open_to = COALESCE($4::text[], connection_profiles.open_to),
			intent = CASE WHEN $5 THEN NULLIF($6, '') ELSE connection_profiles.intent END
	`
	if _, err := f.pool.Exec(ctx, query, userID, change.BirthDatePresent, change.BirthDate, openTo, change.Intent != nil, change.Intent); err != nil {
		return 0, err
	}
	return 0, nil
}

func insertMedia(ctx context.Context, pool *pgxpool.Pool, ownerID uuid.UUID, status string) uuid.UUID {
	return insertMediaOf(ctx, pool, ownerID, media.KindAvatar, status)
}

func insertMediaOf(ctx context.Context, pool *pgxpool.Pool, ownerID uuid.UUID, kind media.Kind, status string) uuid.UUID {
	id := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO media (id, owner_user_id, kind, object_key, content_type, size_bytes, status)
		VALUES ($1, $2, $3, $4, 'image/jpeg', 10, $5)`, id, ownerID, kind, string(kind)+"s/"+id.String()+".jpg", status)
	if err != nil {
		panic(err)
	}
	return id
}

func mediaStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) string {
	t.Helper()

	var s string
	err := pool.QueryRow(context.Background(), "SELECT status FROM media WHERE id = $1", id).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return "gone"
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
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

type testEnv struct {
	pool      *pgxpool.Pool
	api       humatest.TestAPI
	media     *fakeMedia
	feed      *fakeForgetter
	study     *fakeForgetter
	chat      *fakeForgetter
	newcomers *fakeAnnouncer
	push      *fakePush
	words     *fakeTranslator
	groups    *fakeGroups
	module    Module
}

type groupJoin struct {
	UserID      uuid.UUID
	ProgrammeID *uuid.UUID
}

type fakeGroups struct {
	mu    sync.Mutex
	joins []groupJoin
}

func (f *fakeGroups) JoinAutoGroups(_ context.Context, userID uuid.UUID, programmeID *uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.joins = append(f.joins, groupJoin{UserID: userID, ProgrammeID: programmeID})
	return nil
}

func (f *fakeGroups) of(userID uuid.UUID) []groupJoin {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []groupJoin
	for _, j := range f.joins {
		if j.UserID == userID {
			out = append(out, j)
		}
	}
	return out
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
	mu   sync.Mutex
	sent []push.SendArgs
}

func (f *fakePush) Notify(_ context.Context, args push.SendArgs) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, args)
	return nil
}

func (f *fakePush) of(event push.Event, recipientID uuid.UUID) []push.SendArgs {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []push.SendArgs
	for _, a := range f.sent {
		if a.Event == event && a.RecipientIDs[0] == recipientID {
			out = append(out, a)
		}
	}
	return out
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	pool := setupTestDB(t)
	fm := &fakeMedia{pool: pool}
	feed := &fakeForgetter{failFor: map[uuid.UUID]error{}}
	study := &fakeForgetter{failFor: map[uuid.UUID]error{}}
	chat := &fakeForgetter{failFor: map[uuid.UUID]error{}}
	runner := jobs.NewRunner(pool, 1, 0)
	rewardsModule, err := rewards.New(pool, nil, runner)
	if err != nil {
		t.Fatalf("rewards.New failed: %v", err)
	}
	newcomers := &fakeAnnouncer{}
	pushes := &fakePush{}
	words := &fakeTranslator{}
	groups := &fakeGroups{}
	m, err := New(pool, fm, []UserForgetter{feed, study, chat}, rewardsModule, newcomers, groups, pushes, words, runner)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	m.now = func() time.Time {
		return time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	}

	connectionPreferences := &fakeConnectionPreferences{
		pool: pool,
	}
	m.SetConnectionsService(connectionPreferences)

	authModule, err := auth.New(pool, &config.Config{UsosConfigs: map[string]config.UsosCredentials{
		"umcs":  {BaseURL: "https://usos.test", ConsumerKey: "key", ConsumerSecret: "secret"},
		"umlub": {BaseURL: "https://usos.test", ConsumerKey: "key", ConsumerSecret: "secret"},
	}}, nil, nil, nil, nil, nil, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("auth.New failed: %v", err)
	}

	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	m.Register(api)

	return &testEnv{pool: pool, api: api, media: fm, feed: feed, study: study, chat: chat, newcomers: newcomers, push: pushes, words: words, groups: groups, module: m}
}

type testUser struct {
	id     uuid.UUID
	bearer string
}

func (e *testEnv) newUser(t *testing.T, university, email string) testUser {
	t.Helper()
	ctx := context.Background()

	var id uuid.UUID
	err := e.pool.QueryRow(ctx,
		"INSERT INTO users (university_id, email, first_name, last_name, onboarded_at, verified_at, verified_by) VALUES ($1, $2, 'Jan', 'Kowalski', NOW(), NOW(), 'email') RETURNING id",
		university, email).Scan(&id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM media WHERE owner_user_id = $1", id)
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", id)
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM jobs WHERE payload->>'userId' = $1", id.String())
	})

	token := auth.GenerateSessionToken()
	hash := token.Hash()
	if _, err := auth.NewSessionRepository(database.New(e.pool)).CreateSession(ctx, id, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return testUser{id: id, bearer: "Authorization: Bearer " + token.String()}
}

func (e *testEnv) otpUser(t *testing.T) testUser {
	return e.newUser(t, "kul", "profile-"+uuid.NewString()+"@student.kul.pl")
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

	body := decode[map[string]string](t, rec, wantStatus)
	if body["error"] != wantCode {
		t.Errorf(`expected {"error":%q}, got %s`, wantCode, rec.Body.String())
	}
}
