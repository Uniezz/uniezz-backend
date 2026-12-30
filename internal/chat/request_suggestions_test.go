package chat

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) onboarded(t *testing.T, gender string) testUser {
	t.Helper()
	u := e.user(t)
	if _, err := e.pool.Exec(t.Context(), "UPDATE users SET onboarded_at = NOW(), gender = NULLIF($2, '') WHERE id = $1", u.id, gender); err != nil {
		t.Fatalf("onboard: %v", err)
	}
	return u
}

func (e *testEnv) suggested(t *testing.T, viewer testUser) map[uuid.UUID]bool {
	t.Helper()
	out := decode[struct{ Items []Student }](t, e.api.Get("/chat/requests/suggestions", viewer.bearer), http.StatusOK)
	ids := make(map[uuid.UUID]bool, len(out.Items))
	for _, s := range out.Items {
		ids[*s.ID] = true
	}
	if len(ids) != len(out.Items) || len(ids) > suggestions {
		t.Fatalf("got %d suggestions with %d distinct students", len(out.Items), len(ids))
	}
	return ids
}

// allSuggested is every student the viewer may be offered, whatever else the shared test database holds.
func (e *testEnv) allSuggested(t *testing.T, viewer testUser) map[uuid.UUID]bool {
	t.Helper()
	ids, err := e.module.requests.suggest(t.Context(), suggestionFilter{ViewerID: viewer.id, Limit: 100000, OtherGender: otherGenderSuggested, LoadWindow: suggestionLoadWindow})
	if err != nil {
		t.Fatal(err)
	}
	all := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		all[id] = true
	}
	return all
}

func TestListSuggestions(t *testing.T) {
	e := newTestEnv(t)

	t.Run("four of the other gender and one of the same", func(t *testing.T) {
		man, woman := e.onboarded(t, "male"), e.onboarded(t, "female")
		genders := map[uuid.UUID]string{}
		for range 6 {
			genders[e.onboarded(t, "male").id] = "male"
			genders[e.onboarded(t, "female").id] = "female"
		}
		for viewer, other := range map[testUser]string{man: "female", woman: "male"} {
			got := e.suggested(t, viewer)
			others := 0
			for id := range got {
				var gender *string
				if err := e.pool.QueryRow(t.Context(), "SELECT gender FROM users WHERE id = $1", id).Scan(&gender); err != nil {
					t.Fatal(err)
				}
				if gender != nil && *gender == other {
					others++
				}
			}
			if len(got) != suggestions || others != otherGenderSuggested {
				t.Errorf("got %d students, %d of them %s", len(got), others, other)
			}
		}
	})

	t.Run("a viewer without a gender still gets five", func(t *testing.T) {
		for range suggestions {
			e.onboarded(t, "female")
		}
		if got := e.suggested(t, e.onboarded(t, "")); len(got) != suggestions {
			t.Errorf("got %d students", len(got))
		}
	})

	t.Run("only students the viewer can write to", func(t *testing.T) {
		viewer, open := e.onboarded(t, "male"), e.onboarded(t, "female")
		closed, blocked, connected, written := e.onboarded(t, "female"), e.onboarded(t, "female"), e.onboarded(t, "female"), e.onboarded(t, "female")
		staff, unverified, notOnboarded := e.onboarded(t, "female"), e.onboarded(t, "female"), e.user(t)
		if rec := e.api.Patch("/chat/settings/me", closed.bearer, map[string]any{"whoCanMessage": WhoMatches}); rec.Code != http.StatusOK {
			t.Fatalf("close messages: %d %s", rec.Code, rec.Body.String())
		}
		e.block(t, blocked, viewer)
		e.connect(t, viewer, connected)
		e.request(t, viewer, written)
		for query, u := range map[string]testUser{
			"INSERT INTO user_roles (user_id, role) VALUES ($1, 'admin')":           staff,
			"UPDATE users SET verified_at = NULL, verified_by = NULL WHERE id = $1": unverified,
		} {
			if _, err := e.pool.Exec(t.Context(), query, u.id); err != nil {
				t.Fatal(err)
			}
		}

		all := e.allSuggested(t, viewer)
		if !all[open.id] {
			t.Error("a student who accepts messages is missing")
		}
		for name, u := range map[string]testUser{"viewer": viewer, "closed": closed, "blocked": blocked, "connected": connected, "written": written, "staff": staff, "unverified": unverified, "not onboarded": notOnboarded} {
			if all[u.id] {
				t.Errorf("%s was suggested", name)
			}
		}
		if got := e.suggested(t, unverified); len(got) != 0 {
			t.Errorf("an unverified viewer got %d students", len(got))
		}
	})

	t.Run("students with fewer recent requests come first", func(t *testing.T) {
		viewer, busy := e.onboarded(t, "male"), e.onboarded(t, "female")
		for range suggestions {
			e.onboarded(t, "female")
		}
		e.request(t, e.user(t), busy)
		for range 5 {
			if e.suggested(t, viewer)[busy.id] {
				t.Fatal("a student with a request was picked before students without one")
			}
		}
	})
}
