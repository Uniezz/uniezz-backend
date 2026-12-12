package profile

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAnnounceLeaver(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("deleting an account announces the student by name and university", func(t *testing.T) {
		u := e.otpUser(t)
		if _, err := e.pool.Exec(ctx, "UPDATE users SET first_name = 'Anna', last_name = 'Kowalska' WHERE id = $1", u.id); err != nil {
			t.Fatal(err)
		}
		if rec := e.api.Delete("/profile/me", u.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}

		var payloads [][]byte
		rows, err := e.pool.Query(ctx, "SELECT payload FROM jobs WHERE kind = $1 AND created_at >= NOW() - INTERVAL '1 minute'", AnnounceLeaverArgs{}.Kind())
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var p []byte
			if err := rows.Scan(&p); err != nil {
				t.Fatal(err)
			}
			payloads = append(payloads, p)
		}
		var args *AnnounceLeaverArgs
		for _, p := range payloads {
			var a AnnounceLeaverArgs
			if err := json.Unmarshal(p, &a); err == nil && deref(a.FirstName) == "Anna" && deref(a.LastName) == "Kowalska" {
				args = &a
			}
		}
		if args == nil {
			t.Fatalf("no announcement queued for the student, payloads = %s", payloads)
		}
		before := len(e.newcomers.sent())

		if err := e.module.announceLeaver(ctx, *args); err != nil {
			t.Fatalf("announceLeaver: %v", err)
		}

		sent := e.newcomers.sent()[before:]
		if len(sent) != 1 || !strings.HasPrefix(sent[0], "🚪 Student left: Anna Kowalska · KUL · ") || !strings.HasSuffix(sent[0], " students now") {
			t.Errorf("sent = %q", sent)
		}
	})

	t.Run("an account deleted by sign-in, such as one merged into another, is not announced", func(t *testing.T) {
		u := e.otpUser(t)
		marker := "Merged" + strings.ReplaceAll(u.id.String(), "-", "")
		if _, err := e.pool.Exec(ctx, "UPDATE users SET first_name = $2 WHERE id = $1", u.id, marker); err != nil {
			t.Fatal(err)
		}
		if err := e.module.DeleteAccount(ctx, u.id); err != nil {
			t.Fatalf("DeleteAccount: %v", err)
		}

		var n int
		if err := e.pool.QueryRow(ctx, "SELECT COUNT(*) FROM jobs WHERE kind = $1 AND payload->>'firstName' = $2", AnnounceLeaverArgs{}.Kind(), marker).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("announcements = %d, want none", n)
		}
	})
}
