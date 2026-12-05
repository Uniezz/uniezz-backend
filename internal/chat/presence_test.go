package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPresence(t *testing.T) {
	e := newTestEnv(t)
	srv := e.streamServer(t, 0, func(m *Module) { m.presenceGrace = 50 * time.Millisecond })

	t.Run("a partner sees a student come online and, after the grace, the last seen time", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		streamB := openSSE(t, srv, b)
		streamB.expect(t, "ready", time.Second)

		streamA := openSSE(t, srv, a)
		streamA.expect(t, "ready", time.Second)
		var online presenceEvent
		if err := json.Unmarshal([]byte(streamB.expect(t, string(eventPresenceUpdated), time.Second).data), &online); err != nil || online.UserID != a.id || !online.Online {
			t.Fatalf("online event = %+v (%v)", online, err)
		}
		if p := e.conversation(t, b, conversation.ID).Presence; p == nil || !p.Online || p.LastSeenAt != nil {
			t.Errorf("presence while online = %+v", p)
		}

		_ = streamA.body.Body.Close()
		var offline presenceEvent
		if err := json.Unmarshal([]byte(streamB.expect(t, string(eventPresenceUpdated), 2*time.Second).data), &offline); err != nil || offline.Online || offline.LastSeenAt == nil {
			t.Fatalf("offline event = %+v (%v)", offline, err)
		}
		if p := e.conversation(t, b, conversation.ID).Presence; p == nil || p.Online || p.LastSeenAt == nil {
			t.Errorf("presence after leaving = %+v", p)
		}
	})

	t.Run("a student who hides last seen shows neither online nor last seen", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		settings := decode[Settings](t, e.api.Patch("/chat/settings/me", a.bearer, map[string]any{"lastSeenVisible": false}), http.StatusOK)
		if settings.LastSeenVisible || settings.WhoCanMessage != WhoEveryone {
			t.Fatalf("settings = %+v", settings)
		}
		e.subscribe(t, a)

		if p := e.conversation(t, b, conversation.ID).Presence; p == nil || p.Online || p.LastSeenAt != nil {
			t.Errorf("presence = %+v", p)
		}
	})

	t.Run("a message request does not show presence", func(t *testing.T) {
		sender, recipient := e.user(t), e.user(t)
		request := e.request(t, sender, recipient)
		e.subscribe(t, recipient)

		if p := e.conversation(t, sender, request.ID).Presence; p != nil {
			t.Errorf("presence = %+v", p)
		}
	})
}

func TestStoreLastSeen(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a deleted student is skipped without failing the others", func(t *testing.T) {
		alive := e.user(t)
		gone := uuid.New()
		t.Cleanup(func() {
			_, _ = e.pool.Exec(context.Background(), `DELETE FROM chat_last_seen WHERE user_id = ANY($1)`, []uuid.UUID{alive.id, gone})
		})

		if _, err := e.module.presence.touch(context.Background(), []uuid.UUID{alive.id, gone}); err != nil {
			t.Fatalf("touch: %v", err)
		}
		var stored []uuid.UUID
		rows, err := e.pool.Query(context.Background(), `SELECT user_id FROM chat_last_seen WHERE user_id = ANY($1)`, []uuid.UUID{alive.id, gone})
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("scan: %v", err)
			}
			stored = append(stored, id)
		}
		if len(stored) != 1 || stored[0] != alive.id {
			t.Errorf("stored = %v, want only %v", stored, alive.id)
		}
	})
}

func TestHubPresence(t *testing.T) {
	t.Run("reconnecting within the grace announces nothing", func(t *testing.T) {
		h := newHub()
		user := uuid.New()
		first, _ := h.subscribe(user, uuid.New())
		if !first.online {
			t.Fatal("the first stream must announce online")
		}
		if !h.unsubscribe(first) {
			t.Fatal("closing the last stream must start the grace")
		}
		second, _ := h.subscribe(user, uuid.New())
		if second.online || h.settle(user) {
			t.Error("a quick reconnect must not announce online or offline")
		}
		h.unsubscribe(second)
		if !h.settle(user) || h.online(user) {
			t.Error("after the grace without streams the student is offline")
		}
	})

	t.Run("typing and presence are dropped, not queued, for a stream that falls behind", func(t *testing.T) {
		h := newHub()
		user := uuid.New()
		s, _ := h.subscribe(user, uuid.New())
		for range streamQueueSize / 2 {
			h.publish([]uuid.UUID{user}, []byte("x"))
		}
		h.publishEphemeral([]uuid.UUID{user}, []byte("typing"))

		select {
		case <-s.done:
			t.Fatal("an ephemeral event closed the stream")
		default:
		}
		if len(s.events) != streamQueueSize/2 {
			t.Errorf("queued %d events, want %d", len(s.events), streamQueueSize/2)
		}
	})
}
