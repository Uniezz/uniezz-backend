package profile

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestListUnverifiedProfiles(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	marker := "unv" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}

	moderator, verified, unverified := e.otpUser(t), e.otpUser(t), e.otpUser(t)
	exec("INSERT INTO user_roles (user_id, role) VALUES ($1, 'moderator')", moderator.id)
	exec("UPDATE users SET last_name = $2 WHERE id = $1", verified.id, marker)
	exec("UPDATE users SET last_name = $2, verified_at = NULL, verified_by = NULL WHERE id = $1", unverified.id, marker)

	// listed maps every listed student to whether they are verified.
	listed := func(t *testing.T, caller testUser) map[uuid.UUID]bool {
		t.Helper()
		page := decode[struct {
			Items []ProfileSummary `json:"items"`
		}](t, e.api.Get("/profiles?q="+marker, caller.bearer), http.StatusOK)
		got := make(map[uuid.UUID]bool, len(page.Items))
		for _, item := range page.Items {
			got[item.ID] = item.Verified
		}
		return got
	}

	t.Run("staff see unverified students, marked as such", func(t *testing.T) {
		got := listed(t, moderator)
		isVerified, found := got[unverified.id]
		if len(got) != 2 || !got[verified.id] || !found || isVerified {
			t.Errorf("listed = %v, want %s verified and %s not", got, verified.id, unverified.id)
		}
	})

	t.Run("their profile says so too", func(t *testing.T) {
		for _, student := range []testUser{verified, unverified} {
			got := decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), moderator.bearer), http.StatusOK)
			if want := student.id == verified.id; got.Verified != want {
				t.Errorf("verified = %v, want %v", got.Verified, want)
			}
		}
	})

	t.Run("students do not see them", func(t *testing.T) {
		if got := listed(t, verified); len(got) != 1 || !got[verified.id] {
			t.Errorf("listed = %v, want only %s", got, verified.id)
		}
	})
}
