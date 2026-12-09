package profile

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestUsernameProfile(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("normalizes usernames and rejects case-insensitive duplicates", func(t *testing.T) {
		first, second := e.otpUser(t), e.otpUser(t)
		got := decode[Profile](t, e.api.Patch("/profile/me", first.bearer, map[string]any{"username": "Upper_Name.1"}), http.StatusOK)
		if got.Username == nil || *got.Username != "upper_name.1" {
			t.Fatalf("username = %v, want lower-case username", got.Username)
		}

		expectError(t, e.api.Patch("/profile/me", second.bearer, map[string]any{"username": "UPPER_NAME.1"}), http.StatusConflict, "username_taken")
	})

	t.Run("rejects reserved and unsupported usernames", func(t *testing.T) {
		u := e.otpUser(t)
		for _, username := range []string{"admin", "UNIEZZ", "moderator", "has-dash"} {
			expectError(t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": username}), http.StatusBadRequest, "invalid_input")
		}

		if _, err := e.pool.Exec(ctx, "UPDATE users SET username = $2 WHERE id = $1", u.id, "has-dash"); err == nil {
			t.Fatal("database accepted an invalid username")
		}
	})

	t.Run("enforces username length boundaries", func(t *testing.T) {
		for _, username := range []string{"a1_", strings.Repeat("a", 30)} {
			if _, err := cleanUsername(&username); err != nil {
				t.Errorf("cleanUsername(%q): %v", username, err)
			}
		}
		for _, username := range []string{"a1", strings.Repeat("a", 31)} {
			if _, err := cleanUsername(&username); err == nil {
				t.Errorf("cleanUsername(%q) succeeded, want invalid input", username)
			}
		}
	})

	t.Run("allows a username change after 30 days", func(t *testing.T) {
		u := e.otpUser(t)
		first, second := "first"+uuid.NewString()[:8], "second"+uuid.NewString()[:8]
		decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": first}), http.StatusOK)
		decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": strings.ToUpper(first)}), http.StatusOK)
		expectError(t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": second}), http.StatusConflict, "username_change_too_soon")

		if _, err := e.pool.Exec(ctx, "UPDATE users SET username_changed_at = NOW() - INTERVAL '31 days' WHERE id = $1", u.id); err != nil {
			t.Fatal(err)
		}
		got := decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": second}), http.StatusOK)
		if got.Username == nil || *got.Username != second {
			t.Errorf("username = %v, want %s", got.Username, second)
		}
	})

	t.Run("exposes username in public profile", func(t *testing.T) {
		viewer, student := e.otpUser(t), e.newUser(t, "umcs", "username-"+uuid.NewString()+"@umcs.pl")
		username := "public" + uuid.NewString()[:8]
		got := decode[Profile](t, e.api.Patch("/profile/me", student.bearer, map[string]any{"username": username}), http.StatusOK)
		if got.Username == nil {
			t.Fatal("username was not returned by PATCH /profile/me")
		}
		if _, err := e.pool.Exec(ctx, "UPDATE users SET first_name = NULL, last_name = NULL WHERE id = $1", student.id); err != nil {
			t.Fatal(err)
		}

		public := decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)
		if public.Username == nil || *public.Username != username {
			t.Errorf("public username = %v, want %s", public.Username, username)
		}
		if public.FirstName != nil || public.LastName != nil {
			t.Errorf("public names = %v %v, want null", public.FirstName, public.LastName)
		}
	})
}
