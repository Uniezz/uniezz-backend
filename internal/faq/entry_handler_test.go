package faq

import (
	"strings"
	"testing"
	"time"
)

type entryPage struct {
	Items      []Entry `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func TestFAQ(t *testing.T) {
	e := newTestEnv(t)
	author := e.user(t)
	other := e.user(t)
	staff := e.userEmail(t, strings.ToLower(e.publisher))

	t.Run("published list is empty", func(t *testing.T) {
		body := decode[entryPage](t, e.api.Get("/faq", author.bearer), 200)
		if len(body.Items) != 0 || body.NextCursor != nil {
			t.Fatalf("got %#v", body)
		}
	})

	t.Run("requires a session", func(t *testing.T) {
		if rec := e.api.Get("/faq"); rec.Code != 401 {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
		if rec := e.api.Post("/faq/proposals", map[string]any{"question": "How do I sign in?", "answer": "Use USOS."}); rec.Code != 401 {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	var proposed Entry
	t.Run("a proposal shows in the published list to its author only", func(t *testing.T) {
		proposed = decode[Entry](t, e.api.Post("/faq/proposals", author.bearer, map[string]any{
			"question": "<b>How do I reset it?</b>",
			"answer":   "Ask the dean's office.",
		}), 201)
		if proposed.Status != statusProposed || proposed.Question != "How do I reset it?" {
			t.Fatalf("got %#v", proposed)
		}

		published := decode[entryPage](t, e.api.Get("/faq", author.bearer), 200)
		if len(published.Items) != 1 || published.Items[0].ID != proposed.ID || !published.Items[0].IsMine {
			t.Fatalf("author's published list = %#v", published.Items)
		}
		othersView := decode[entryPage](t, e.api.Get("/faq", other.bearer), 200)
		if len(othersView.Items) != 0 {
			t.Fatalf("other student's published list = %#v", othersView.Items)
		}

		mine := decode[entryPage](t, e.api.Get("/faq/proposals", author.bearer), 200)
		if len(mine.Items) != 1 || mine.Items[0].ID != proposed.ID || !mine.Items[0].IsMine {
			t.Fatalf("mine = %#v", mine.Items)
		}
		theirs := decode[entryPage](t, e.api.Get("/faq/proposals", other.bearer), 200)
		if len(theirs.Items) != 0 {
			t.Fatalf("other student saw %#v", theirs.Items)
		}
	})

	t.Run("rejects a question that is too short", func(t *testing.T) {
		expectError(t, e.api.Post("/faq/proposals", author.bearer, map[string]any{
			"question": "Hi",
			"answer":   "No.",
		}), 400, "invalid_input")
	})

	// read by the other student: the author's pending proposal is theirs alone
	t.Run("published page hides others' proposals and rejected entries", func(t *testing.T) {
		now := time.Now().UTC()
		e.insert(t, author.id, statusPublished, now.Add(-2*time.Hour))
		e.insert(t, author.id, statusPublished, now.Add(-time.Hour))
		e.insert(t, author.id, "rejected", now)
		e.insert(t, other.id, "rejected", now)

		page := decode[entryPage](t, e.api.Get("/faq?limit=1", other.bearer), 200)
		if len(page.Items) != 1 || page.Items[0].Status != statusPublished || page.Items[0].IsMine || page.NextCursor == nil {
			t.Fatalf("first page = %#v", page)
		}
		next := decode[entryPage](t, e.api.Get("/faq?limit=1&cursor="+*page.NextCursor, other.bearer), 200)
		if len(next.Items) != 1 || next.Items[0].ID == page.Items[0].ID || next.NextCursor != nil {
			t.Fatalf("second page = %#v", next)
		}
	})

	t.Run("only a configured publisher can publish, in every language", func(t *testing.T) {
		body := map[string]any{"texts": allTexts("Where is the dean?")}
		expectError(t, e.api.Post("/faq", author.bearer, body), 403, "forbidden")

		partial := allTexts("Where is the dean?")
		delete(partial, "es")
		expectError(t, e.api.Post("/faq", staff.bearer, map[string]any{"texts": partial}), 400, "invalid_input")

		published := decode[Entry](t, e.api.Post("/faq", staff.bearer, body), 201)
		if published.Status != statusPublished || published.Language != "pl" || !published.IsMine {
			t.Fatalf("got %#v", published)
		}
		e.setLanguage(t, author, "en")
		page := decode[entryPage](t, e.api.Get("/faq?limit=1", author.bearer), 200)
		if len(page.Items) != 1 || page.Items[0].Question != "Where is the dean? (en)" || page.Items[0].Language != "en" {
			t.Fatalf("published list = %#v", page.Items)
		}
		page = decode[entryPage](t, e.api.Get("/faq?limit=1&lang=es", author.bearer), 200)
		if len(page.Items) != 1 || page.Items[0].Question != "Where is the dean? (es)" || page.Items[0].Language != "es" {
			t.Fatalf("lang=es list = %#v", page.Items)
		}
		expectError(t, e.api.Get("/faq?lang=fr", author.bearer), 400, "invalid_input")
		e.setLanguage(t, author, "pl")
	})

	t.Run("a proposal keeps the language it was written in", func(t *testing.T) {
		proposal := decode[Entry](t, e.api.Post("/faq/proposals", other.bearer, map[string]any{
			"question": "Jak dostać akademik?",
			"answer":   "Złóż wniosek w USOSweb.",
			"language": "pl",
		}), 201)
		if proposal.Language != "pl" {
			t.Fatalf("got %#v", proposal)
		}
		expectError(t, e.api.Post("/faq/proposals", other.bearer, map[string]any{
			"question": "Jak dostać akademik?",
			"answer":   "Złóż wniosek.",
			"language": "fr",
		}), 400, "invalid_input")
	})

	t.Run("search matches every word in the question or answer, any case and accents", func(t *testing.T) {
		texts := allTexts("Jak dostać stypendium?")
		texts["pl"] = EntryText{Question: "Jak dostać stypendium?", Answer: "Złóż wniosek w dziekanacie."}
		found := decode[Entry](t, e.api.Post("/faq", staff.bearer, map[string]any{"texts": texts}), 201)

		search := func(q string) []Entry {
			return decode[entryPage](t, e.api.Get("/faq?lang=pl&limit=50&q="+q, other.bearer), 200).Items
		}
		// "zloz" finds "Złóż" in the answer; both words must match
		if got := search("STYPENDIUM+zloz"); len(got) != 1 || got[0].ID != found.ID {
			t.Fatalf("q=STYPENDIUM zloz = %#v", got)
		}
		if got := search("stypendium+akademik"); len(got) != 0 {
			t.Fatalf("q=stypendium akademik = %#v", got)
		}
		expectError(t, e.api.Get("/faq?q=ab", other.bearer), 400, "invalid_input")
	})

	t.Run("an entry without the reader's language comes in its own", func(t *testing.T) {
		e.setLanguage(t, other, "ru")
		page := decode[entryPage](t, e.api.Get("/faq?limit=50", other.bearer), 200)
		for _, item := range page.Items {
			if item.Question == "Jak się zalogować?" && item.Language != "pl" {
				t.Fatalf("legacy entry = %#v", item)
			}
		}
	})
}
