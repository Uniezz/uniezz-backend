package push

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) queued(t *testing.T, marker uuid.UUID) []SendArgs {
	t.Helper()
	rows, err := e.pool.Query(context.Background(),
		"SELECT payload::text FROM jobs WHERE kind = $1 AND payload::text LIKE '%' || $2 || '%' ORDER BY created_at, id", SendArgs{}.Kind(), marker.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []SendArgs
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, SendArgs{Preview: payload})
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM jobs WHERE kind = $1 AND payload::text LIKE '%' || $2 || '%'", SendArgs{}.Kind(), marker.String())
	})
	return out
}

func TestNotify(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("every message of a direct conversation is pushed", func(t *testing.T) {
		sender, recipient := e.user(t, "pl"), e.user(t, "pl")
		conversationID := uuid.New()
		for _, preview := range []string{"one", "two", "three"} {
			args := SendArgs{Event: EventMessage, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id, ConversationID: &conversationID, Preview: preview}
			if err := e.module.Notify(ctx, args); err != nil {
				t.Fatal(err)
			}
		}
		if jobs := e.queued(t, conversationID); len(jobs) != 3 {
			t.Fatalf("queued %d jobs, want 3", len(jobs))
		}
	})

	t.Run("every message of a group is pushed", func(t *testing.T) {
		sender, recipient := e.user(t, "pl"), e.user(t, "pl")
		conversationID := uuid.New()
		group := "Informatyka"
		for _, preview := range []string{"one", "two", "three"} {
			args := SendArgs{Event: EventMessage, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id, ConversationID: &conversationID, GroupName: &group, Preview: preview}
			if err := e.module.Notify(ctx, args); err != nil {
				t.Fatal(err)
			}
		}
		if jobs := e.queued(t, conversationID); len(jobs) != 3 {
			t.Fatalf("queued %d jobs, want 3", len(jobs))
		}
	})

	t.Run("matches and requests are never collapsed, and previews are cut short", func(t *testing.T) {
		sender, recipient := e.user(t, "pl"), e.user(t, "pl")
		for range 2 {
			if err := e.module.Notify(ctx, SendArgs{Event: EventMatch, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id, Preview: strings.Repeat("x", 500)}); err != nil {
				t.Fatal(err)
			}
		}
		jobs := e.queued(t, recipient.id)
		if len(jobs) != 2 {
			t.Fatalf("queued %d match jobs, want 2", len(jobs))
		}
		if strings.Contains(jobs[0].Preview, strings.Repeat("x", maxPreviewLength+1)) {
			t.Errorf("preview was not shortened")
		}
	})
}

func TestEngagementCap(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.user(t, "pl")
	for _, args := range []SendArgs{
		{Event: EventLikesWaiting, Count: 3},
		{Event: EventQuestsWaiting},
		{Event: EventWeeklyDigest, Count: 2, Coins: 5},
	} {
		args.RecipientIDs = []uuid.UUID{u.id}
		if err := e.module.Notify(ctx, args); err != nil {
			t.Fatal(err)
		}
	}
	if jobs := e.queued(t, u.id); len(jobs) != 1 || !strings.Contains(jobs[0].Preview, string(EventLikesWaiting)) {
		t.Errorf("queued %+v, want only the first push of the day", jobs)
	}
}
