package profile

import (
	"context"
	"net/http"
	"testing"
)

func TestLatinNames(t *testing.T) {
	e := newTestEnv(t)

	for _, field := range []string{"firstName", "lastName"} {
		t.Run("a new "+field+" in Cyrillic is rejected", func(t *testing.T) {
			u := e.otpUser(t)
			expectError(t, e.api.Patch("/profile/me", u.bearer, map[string]any{field: "Кирилл"}), http.StatusBadRequest, "invalid_input")
		})
	}

	t.Run("a Cyrillic name saved earlier can be sent again with another change", func(t *testing.T) {
		u := e.otpUser(t)
		if _, err := e.pool.Exec(context.Background(), "UPDATE users SET first_name = 'Кирилл' WHERE id = $1", u.id); err != nil {
			t.Fatalf("set name: %v", err)
		}
		got := decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"firstName": "Кирилл", "bio": "Cześć"}), http.StatusOK)
		if got.FirstName == nil || *got.FirstName != "Кирилл" || got.Bio == nil {
			t.Errorf("profile = %+v", got)
		}
	})
}
