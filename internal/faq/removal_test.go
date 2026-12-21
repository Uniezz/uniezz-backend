package faq

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) entry(t *testing.T, author uuid.UUID, status string) uuid.UUID {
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

func (e *testEnv) status(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var status string
	if err := e.pool.QueryRow(context.Background(), "SELECT status FROM faq_entries WHERE id = $1", id).Scan(&status); err != nil {
		t.Fatalf("get faq entry status: %v", err)
	}
	return status
}

func TestRejectProposal(t *testing.T) {
	e := newTestEnv(t)
	m := New(e.pool, nil)
	ctx := context.Background()

	t.Run("rejecting a proposal twice succeeds", func(t *testing.T) {
		id := e.entry(t, e.user(t).id, statusProposed)

		for range 2 {
			if err := m.RejectProposal(ctx, id); err != nil {
				t.Fatalf("reject: %v", err)
			}
		}
		if got := e.status(t, id); got != statusRejected {
			t.Errorf("expected status %q, got %q", statusRejected, got)
		}
	})

	t.Run("a published entry cannot be rejected", func(t *testing.T) {
		id := e.entry(t, e.user(t).id, statusPublished)

		if err := m.RejectProposal(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
		if got := e.status(t, id); got != statusPublished {
			t.Errorf("expected status %q, got %q", statusPublished, got)
		}
	})

	t.Run("an unknown entry is not found", func(t *testing.T) {
		if err := m.RejectProposal(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})
}

func TestRemoveEntry(t *testing.T) {
	e := newTestEnv(t)
	m := New(e.pool, nil)
	ctx := context.Background()

	t.Run("removing returns the author once, then nothing", func(t *testing.T) {
		author := e.user(t)
		id := e.entry(t, author.id, statusPublished)

		for _, want := range []uuid.UUID{author.id, uuid.Nil} {
			got, err := m.RemoveEntry(ctx, id)
			if err != nil {
				t.Fatalf("remove: %v", err)
			}
			if got != want {
				t.Errorf("expected author %s, got %s", want, got)
			}
		}
	})

	t.Run("removals at once report the author only once", func(t *testing.T) {
		author := e.user(t)
		id := e.entry(t, author.id, statusProposed)

		var wg sync.WaitGroup
		authors := make([]uuid.UUID, 5)
		errs := make([]error, len(authors))
		for i := range authors {
			wg.Go(func() {
				authors[i], errs[i] = m.RemoveEntry(ctx, id)
			})
		}
		wg.Wait()

		reported := 0
		for i := range authors {
			if errs[i] != nil {
				t.Errorf("remove: %v", errs[i])
			}
			if authors[i] == author.id {
				reported++
			}
		}
		if reported != 1 {
			t.Errorf("expected the author once, got %d", reported)
		}
	})
}
