package profile

import (
	"context"
	"errors"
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
	t.Run("a reset clears the username so the student can choose another at once", func(t *testing.T) {
		u := e.otpUser(t)
		decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": "reset" + uuid.NewString()[:8]}), http.StatusOK)

		if err := e.module.ResetUsername(ctx, u.id); err != nil {
			t.Fatalf("ResetUsername: %v", err)
		}
		var username, changedAt *string
		if err := e.pool.QueryRow(ctx, "SELECT username, username_changed_at::text FROM users WHERE id = $1", u.id).Scan(&username, &changedAt); err != nil {
			t.Fatal(err)
		}
		if username != nil || changedAt != nil {
			t.Fatalf("username = %v, changed at %v, want both null", username, changedAt)
		}
		decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": "again" + uuid.NewString()[:8]}), http.StatusOK)
	})

	t.Run("a staff member's username is not reset", func(t *testing.T) {
		u := e.otpUser(t)
		username := "staff" + uuid.NewString()[:8]
		decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"username": username}), http.StatusOK)
		if _, err := e.pool.Exec(ctx, "INSERT INTO user_roles (user_id, role) VALUES ($1, 'moderator')", u.id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), "DELETE FROM user_roles WHERE user_id = $1", u.id) })

		if err := e.module.ResetUsername(ctx, u.id); !errors.Is(err, ErrStaff) {
			t.Fatalf("ResetUsername = %v, want ErrStaff", err)
		}
		var got *string
		if err := e.pool.QueryRow(ctx, "SELECT username FROM users WHERE id = $1", u.id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got == nil || *got != username {
			t.Errorf("username = %v, want %s", got, username)
		}
	})

	t.Run("resetting a missing student is not found", func(t *testing.T) {
		if err := e.module.ResetUsername(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("ResetUsername = %v, want ErrNotFound", err)
		}
	})
	t.Run("a student with no name and no username is left out of cards", func(t *testing.T) {
		nameless, named := e.otpUser(t), e.otpUser(t)
		username := "card" + uuid.NewString()[:8]
		if _, err := e.pool.Exec(ctx, "UPDATE users SET onboarded_at = NOW(), first_name = NULL, last_name = NULL, username = NULL WHERE id = $1", nameless.id); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE users SET onboarded_at = NOW(), first_name = NULL, last_name = NULL, username = $2 WHERE id = $1", named.id, username); err != nil {
			t.Fatal(err)
		}

		var ids []uuid.UUID
		rows, err := e.pool.Query(ctx, "SELECT id FROM profile_cards WHERE id = ANY($1)", []uuid.UUID{nameless.id, named.id})
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if len(ids) != 1 || ids[0] != named.id {
			t.Errorf("cards = %v, want only %s", ids, named.id)
		}
	})
}
