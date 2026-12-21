package moderation

import (
	"context"
	"net/http"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/google/uuid"
)

func (e *testEnv) faqEntry(t *testing.T, author uuid.UUID, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := e.pool.QueryRow(context.Background(), `
		INSERT INTO faq_entries (author_id, texts, status)
		VALUES ($1, '{"pl": {"question": "Jak się zalogować?", "answer": "Kontem uczelni."}}', $2)
		RETURNING id`, author, status).Scan(&id)
	if err != nil {
		t.Fatalf("insert faq entry: %v", err)
	}
	return id
}

func (e *testEnv) journaled(t *testing.T, targetID uuid.UUID, actionType ActionType) int {
	t.Helper()
	var n int
	err := e.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM moderation_actions WHERE target_id = $1 AND type = $2", targetID, actionType).Scan(&n)
	if err != nil {
		t.Fatalf("count moderation actions: %v", err)
	}
	return n
}

func TestRejectFaqProposal(t *testing.T) {
	e := newTestEnv(t)
	path := func(id uuid.UUID) string { return "/moderation/faq/" + id.String() + "/approval" }

	t.Run("a moderator rejects a proposal, again without an error", func(t *testing.T) {
		moderator := e.staff(t, auth.RoleModerator)
		id := e.faqEntry(t, e.user(t).id, "proposed")

		for range 2 {
			if rec := e.api.Delete(path(id), moderator.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected %d, got %d: %s", http.StatusNoContent, rec.Code, rec.Body.String())
			}
		}

		var status string
		if err := e.pool.QueryRow(context.Background(), "SELECT status FROM faq_entries WHERE id = $1", id).Scan(&status); err != nil {
			t.Fatalf("get status: %v", err)
		}
		if status != "rejected" {
			t.Errorf("expected rejected, got %q", status)
		}
		if n := e.journaled(t, id, ActionRejectFaqProposal); n != 2 {
			t.Errorf("expected 2 journal rows, got %d", n)
		}
	})

	t.Run("a published entry is not found and nothing is journaled", func(t *testing.T) {
		moderator := e.staff(t, auth.RoleModerator)
		id := e.faqEntry(t, e.user(t).id, "published")

		expectError(t, e.api.Delete(path(id), moderator.bearer), http.StatusNotFound, "not_found")

		if n := e.journaled(t, id, ActionRejectFaqProposal); n != 0 {
			t.Errorf("expected no journal rows, got %d", n)
		}
	})

	t.Run("a student is forbidden", func(t *testing.T) {
		student := e.user(t)
		id := e.faqEntry(t, student.id, "proposed")

		expectError(t, e.api.Delete(path(id), student.bearer), http.StatusForbidden, "forbidden")
	})

	t.Run("a request without a session is unauthorized", func(t *testing.T) {
		if rec := e.api.Delete(path(uuid.New())); rec.Code != http.StatusUnauthorized {
			t.Errorf("expected %d, got %d", http.StatusUnauthorized, rec.Code)
		}
	})
}

func TestRemoveFaqEntry(t *testing.T) {
	e := newTestEnv(t)
	path := func(id uuid.UUID) string { return "/moderation/faq/" + id.String() + "?reason=spam" }
	exists := func(t *testing.T, id uuid.UUID) bool {
		t.Helper()
		var found bool
		if err := e.pool.QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM faq_entries WHERE id = $1)", id).Scan(&found); err != nil {
			t.Fatalf("check faq entry: %v", err)
		}
		return found
	}

	t.Run("a moderator removes an entry and the author is told once", func(t *testing.T) {
		moderator := e.staff(t, auth.RoleModerator)
		author := e.user(t)
		id := e.faqEntry(t, author.id, "published")

		for range 2 {
			if rec := e.api.Delete(path(id), moderator.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected %d, got %d: %s", http.StatusNoContent, rec.Code, rec.Body.String())
			}
		}

		if exists(t, id) {
			t.Errorf("expected the entry to be gone")
		}
		if n := e.journaled(t, id, ActionRemoveFaqEntry); n != 2 {
			t.Errorf("expected 2 journal rows, got %d", n)
		}
		if n := e.push.to(author.id); n != 1 {
			t.Errorf("expected 1 push, got %d", n)
		}
		var statements int
		if err := e.pool.QueryRow(context.Background(),
			"SELECT count(*) FROM jobs WHERE kind = $1 AND payload->>'userId' = $2",
			SendStatementArgs{}.Kind(), author.id.String()).Scan(&statements); err != nil {
			t.Fatalf("count statements: %v", err)
		}
		if statements != 1 {
			t.Errorf("expected 1 statement, got %d", statements)
		}
	})

	t.Run("a removal without a reason changes nothing", func(t *testing.T) {
		moderator := e.staff(t, auth.RoleModerator)
		id := e.faqEntry(t, e.user(t).id, "proposed")

		expectError(t, e.api.Delete("/moderation/faq/"+id.String(), moderator.bearer), http.StatusBadRequest, "invalid_input")
		if !exists(t, id) {
			t.Errorf("expected the entry to stay")
		}
	})

	t.Run("a student is forbidden", func(t *testing.T) {
		student := e.user(t)
		id := e.faqEntry(t, student.id, "published")

		expectError(t, e.api.Delete(path(id), student.bearer), http.StatusForbidden, "forbidden")

		if !exists(t, id) {
			t.Errorf("expected the entry to stay")
		}
	})

	t.Run("a request without a session is unauthorized", func(t *testing.T) {
		if rec := e.api.Delete(path(uuid.New())); rec.Code != http.StatusUnauthorized {
			t.Errorf("expected %d, got %d", http.StatusUnauthorized, rec.Code)
		}
	})
}
