package stats

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/stores"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
)

type fakeProfiles struct{ known []uuid.UUID }

func (fakeProfiles) Growth(context.Context) ([]profile.GrowthDay, error) {
	return []profile.GrowthDay{{Date: "2026-12-24", Joined: 29, Verified: 21}}, nil
}

func (f fakeProfiles) Summaries(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]profile.ProfileSummary, error) {
	out := map[uuid.UUID]profile.ProfileSummary{}
	for _, id := range ids {
		if slices.Contains(f.known, id) {
			out[id] = profile.ProfileSummary{ID: id, Roles: []auth.Role{}}
		}
	}
	return out, nil
}

type fakeLog struct {
	rows [][]json.RawMessage
	err  error
}

func (f fakeLog) Query(context.Context, string) ([][]json.RawMessage, error) { return f.rows, f.err }

type fakeStores struct{}

func (fakeStores) AppStore(context.Context) (*stores.Rating, error) { return nil, errors.New("down") }
func (fakeStores) GooglePlay(context.Context) (*stores.Rating, error) {
	return &stores.Rating{Average: 4.5, Count: 5}, nil
}

func TestActivity(t *testing.T) {
	kept, deleted := uuid.New(), uuid.New()
	ids, _ := json.Marshal([]uuid.UUID{kept, deleted})
	m := New(fakeProfiles{known: []uuid.UUID{kept}}, fakeLog{rows: [][]json.RawMessage{
		{json.RawMessage(`"2026-12-23"`), ids}, {json.RawMessage(`"2026-12-24"`), ids},
	}}, fakeStores{}, "test")

	days, students, err := m.activity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(students) != 1 || students[0].ID != kept {
		t.Errorf("students = %+v, want only %s, once", students, kept)
	}
	if len(days) != 2 || days[1].Date != "2026-12-24" || !slices.Equal(days[1].StudentIDs, []uuid.UUID{kept}) {
		t.Errorf("days = %+v, want two days without the deleted account", days)
	}

	m.requests = fakeLog{err: errors.New("down")}
	if _, _, err := m.activity(context.Background()); !errors.Is(err, ErrActivityUnavailable) {
		t.Errorf("err = %v, want ErrActivityUnavailable", err)
	}
}

func TestStoreRatings(t *testing.T) {
	got := New(fakeProfiles{}, fakeLog{}, fakeStores{}, "test").storeRatings(context.Background())
	if len(got) != 1 || got[0].Store != StoreGooglePlay || got[0].Average == nil || *got[0].Average != 4.5 || got[0].Count != 5 {
		t.Errorf("ratings = %+v, want only Google Play", got)
	}
}

func TestStatsAccess(t *testing.T) {
	if testing.Short() || os.Getenv("DATABASE_URL") == "" {
		t.Skip("needs a database")
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	authModule, err := auth.New(pool, &config.Config{UsosConfigs: map[string]config.UsosCredentials{
		"umcs":  {BaseURL: "https://usos.test", ConsumerKey: "key", ConsumerSecret: "secret"},
		"umlub": {BaseURL: "https://usos.test", ConsumerKey: "key", ConsumerSecret: "secret"},
	}}, nil, nil, nil, nil, nil, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	New(fakeProfiles{}, fakeLog{}, fakeStores{}, "test").Register(api)

	bearer := func(role string) string {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, "INSERT INTO users (university_id, email, verified_at, verified_by) VALUES ('umcs', $1, NOW(), 'email') RETURNING id",
			"stats-"+uuid.NewString()+"@example.test").Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx, "DELETE FROM user_roles WHERE user_id = $1", id)
			_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", id)
		})
		if _, err := pool.Exec(ctx, "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", id, role); err != nil {
			t.Fatal(err)
		}
		token := auth.GenerateSessionToken()
		hash := token.Hash()
		if _, err := auth.NewSessionRepository(database.New(pool)).CreateSession(ctx, id, hash[:], time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return "Authorization: Bearer " + token.String()
	}
	admin, moderator := bearer("admin"), bearer("moderator")

	for _, path := range []string{"/stats/growth", "/stats/activity", "/stats/features", "/stats/store-ratings"} {
		t.Run(path+" is for admins only", func(t *testing.T) {
			for _, c := range []struct {
				who  string
				rec  *httptest.ResponseRecorder
				want int
			}{
				{"admin", api.Get(path, admin), http.StatusOK},
				{"moderator", api.Get(path, moderator), http.StatusForbidden},
				{"nobody", api.Get(path), http.StatusUnauthorized},
			} {
				if c.rec.Code != c.want {
					t.Errorf("%s got %d, want %d: %s", c.who, c.rec.Code, c.want, c.rec.Body)
				}
			}
		})
	}
}
