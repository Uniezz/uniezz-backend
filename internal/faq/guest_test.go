package faq

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) findEntry(t *testing.T, query string, id uuid.UUID, headers ...any) (Entry, bool) {
	t.Helper()
	cursor := ""
	for range 500 {
		page := decode[entryPage](t, e.api.Get("/faq?limit=50"+query+cursor, headers...), http.StatusOK)
		for _, item := range page.Items {
			if item.ID == id {
				return item, true
			}
		}
		if page.NextCursor == nil {
			break
		}
		cursor = "&cursor=" + url.QueryEscape(*page.NextCursor)
	}
	return Entry{}, false
}

func TestFAQForGuests(t *testing.T) {
	e := newTestEnv(t)
	staff := e.userEmail(t, strings.ToLower(e.publisher))

	t.Run("a guest reads published entries in Polish by default", func(t *testing.T) {
		published := decode[Entry](t, e.api.Post("/faq", staff.bearer, map[string]any{"texts": allTexts("Where is the library?")}), http.StatusCreated)

		got, ok := e.findEntry(t, "", published.ID)
		if !ok {
			t.Fatalf("published entry %v not listed for a guest", published.ID)
		}
		if got.Language != guestLanguage || got.Question != "Where is the library? (pl)" || got.IsMine {
			t.Errorf("guest entry = %#v", got)
		}
	})

	t.Run("a guest reads in the language they ask for", func(t *testing.T) {
		published := decode[Entry](t, e.api.Post("/faq", staff.bearer, map[string]any{"texts": allTexts("Where is the canteen?")}), http.StatusCreated)

		got, ok := e.findEntry(t, "&lang=en", published.ID)
		if !ok || got.Language != "en" || got.Question != "Where is the canteen? (en)" {
			t.Errorf("guest entry = %#v, listed %v", got, ok)
		}
	})

	t.Run("a guest never sees pending proposals", func(t *testing.T) {
		author := e.user(t)
		proposal := e.propose(t, author)

		if _, ok := e.findEntry(t, "", proposal.ID); ok {
			t.Errorf("proposal %v listed for a guest", proposal.ID)
		}
		if got, ok := e.findEntry(t, "", proposal.ID, author.bearer); !ok || !got.IsMine {
			t.Errorf("author's own proposal = %#v, listed %v", got, ok)
		}
	})

	t.Run("an invalid token is 401 instead of the guest list", func(t *testing.T) {
		expectError(t, e.api.Get("/faq", "Authorization: Bearer not-a-token"), http.StatusUnauthorized, "unauthorized")
	})
}
