package profile

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
)

func TestCompleteOnboarding(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	newcomer := func(t *testing.T, lastName string) testUser {
		t.Helper()
		u := e.newUser(t, "umcs", "onboarding-"+uuid.NewString()+"@umcs.pl")
		if _, err := e.pool.Exec(ctx, "UPDATE users SET onboarded_at = NULL, last_name = $2 WHERE id = $1", u.id, lastName); err != nil {
			t.Fatal(err)
		}
		return u
	}
	setUsername := func(t *testing.T, u testUser) {
		t.Helper()
		username := "onb" + uuid.NewString()[:8]
		decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": username}), http.StatusOK)
	}

	t.Run("sets onboardedAt once and keeps it on a second call", func(t *testing.T) {
		u := newcomer(t, "Nowak")
		if p := decode[Profile](t, e.api.Get("/profile/me", u.bearer), http.StatusOK); p.OnboardedAt != nil {
			t.Fatalf("onboardedAt = %v before onboarding, want null", p.OnboardedAt)
		}

		expectError(t, e.api.Post("/profile/onboarding", u.bearer), http.StatusBadRequest, "username_required")
		if p := decode[Profile](t, e.api.Get("/profile/me", u.bearer), http.StatusOK); p.OnboardedAt != nil {
			t.Fatalf("onboardedAt = %v after rejected onboarding, want null", p.OnboardedAt)
		}
		setUsername(t, u)
		if rec := e.api.Post("/profile/onboarding", u.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		first := decode[Profile](t, e.api.Get("/profile/me", u.bearer), http.StatusOK).OnboardedAt
		if first == nil {
			t.Fatal("onboardedAt is still null")
		}

		if rec := e.api.Put("/profile/onboarding", u.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 on repeat, got %d", rec.Code)
		}
		second := decode[Profile](t, e.api.Get("/profile/me", u.bearer), http.StatusOK).OnboardedAt
		if second == nil || !second.Equal(*first) {
			t.Errorf("onboardedAt changed from %v to %v", first, second)
		}
	})

	t.Run("a student onboarded before usernames existed can call it again without one", func(t *testing.T) {
		u := e.newUser(t, "umcs", "onboarding-"+uuid.NewString()+"@umcs.pl")
		if _, err := e.pool.Exec(ctx, "UPDATE users SET onboarded_at = NOW(), username = NULL WHERE id = $1", u.id); err != nil {
			t.Fatal(err)
		}

		if rec := e.api.Put("/profile/onboarding", u.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("the student list shows a student only after onboarding", func(t *testing.T) {
		viewer := e.otpUser(t)
		tag := "onb" + uuid.NewString()[:8]
		u := newcomer(t, tag)
		listed := func() bool {
			body := decode[struct {
				Items []ProfileSummary `json:"items"`
			}](t, e.api.Get("/profiles?"+url.Values{"q": {tag}}.Encode(), viewer.bearer), http.StatusOK)
			return len(body.Items) == 1 && body.Items[0].ID == u.id
		}

		if listed() {
			t.Fatal("listed before onboarding")
		}
		setUsername(t, u)
		if rec := e.api.Put("/profile/onboarding", u.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", rec.Code)
		}
		if !listed() {
			t.Error("not listed after onboarding")
		}
	})

	t.Run("the first call queues one newcomer announcement and a repeat queues none", func(t *testing.T) {
		u := newcomer(t, "Wiśniewska")
		setUsername(t, u)
		announcements := func() int {
			var n int
			err := e.pool.QueryRow(ctx, "SELECT COUNT(*) FROM jobs WHERE kind = $1 AND payload->>'userId' = $2",
				AnnounceNewcomerArgs{}.Kind(), u.id.String()).Scan(&n)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}

		for range 2 {
			if rec := e.api.Put("/profile/onboarding", u.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d", rec.Code)
			}
		}
		if n := announcements(); n != 1 {
			t.Errorf("got %d announcement jobs, want 1", n)
		}
	})

	t.Run("the first call puts the student into their group chats and a repeat does not", func(t *testing.T) {
		u := newcomer(t, "Zielińska")
		setUsername(t, u)

		for range 2 {
			if rec := e.api.Put("/profile/onboarding", u.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d", rec.Code)
			}
		}
		if joins := e.groups.of(u.id); len(joins) != 1 || joins[0].ProgrammeID != nil {
			t.Errorf("joins = %+v, want one for every group", joins)
		}
	})

	t.Run("needs a session", func(t *testing.T) {
		expectError(t, e.api.Put("/profile/onboarding"), http.StatusUnauthorized, "unauthorized")
		expectError(t, e.api.Post("/profile/onboarding"), http.StatusUnauthorized, "unauthorized")
	})
}
