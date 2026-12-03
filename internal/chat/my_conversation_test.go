package chat

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestUpdateMyConversation(t *testing.T) {
	e := newTestEnv(t)

	update := func(u testUser, id uuid.UUID, body map[string]any) *httptest.ResponseRecorder {
		return e.api.Patch("/chat/conversations/"+id.String()+"/me", u.bearer, body)
	}
	type page struct {
		Items      []Conversation
		NextCursor *string
	}
	listIDs := func(t *testing.T, u testUser, limit string) []uuid.UUID {
		t.Helper()
		var ids []uuid.UUID
		params := url.Values{"limit": {limit}}
		for range 20 {
			p := decode[page](t, e.api.Get("/chat/conversations?"+params.Encode(), u.bearer), http.StatusOK)
			for _, c := range p.Items {
				ids = append(ids, c.ID)
			}
			if p.NextCursor == nil {
				return ids
			}
			params.Set("cursor", *p.NextCursor)
		}
		t.Fatal("list did not end")
		return nil
	}
	chats := func(t *testing.T, me testUser, n int) []uuid.UUID {
		t.Helper()
		ids := make([]uuid.UUID, n)
		for i := range n {
			friend := e.befriend(t, me)
			ids[i] = e.direct(t, friend, me).ID
			e.send(t, friend, ids[i], "hi")
		}
		return ids
	}

	t.Run("pinned conversations come first on every page, and unpinning puts one back by activity", func(t *testing.T) {
		me := e.user(t)
		ids := chats(t, me, 5)
		pinned := decode[Conversation](t, update(me, ids[0], map[string]any{"pinned": true}), http.StatusOK)
		if !pinned.Pinned {
			t.Fatalf("response = %+v, want pinned", pinned)
		}
		decode[Conversation](t, update(me, ids[0], map[string]any{"pinned": true}), http.StatusOK)

		want := []uuid.UUID{ids[0], ids[4], ids[3], ids[2], ids[1]}
		if got := listIDs(t, me, "2"); !slices.Equal(got, want) {
			t.Errorf("order = %v, want %v", got, want)
		}
		decode[Conversation](t, update(me, ids[0], map[string]any{"pinned": false}), http.StatusOK)
		if got := listIDs(t, me, "50"); !slices.Equal(got, []uuid.UUID{ids[4], ids[3], ids[2], ids[1], ids[0]}) {
			t.Errorf("order after unpinning = %v", got)
		}
	})

	t.Run("a fourth pin is rejected, also when four arrive at once", func(t *testing.T) {
		me := e.user(t)
		ids := chats(t, me, 6)

		var wg sync.WaitGroup
		for _, id := range ids {
			wg.Go(func() { update(me, id, map[string]any{"pinned": true}) })
		}
		wg.Wait()
		var pinned int
		if err := e.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM chat_members WHERE user_id = $1 AND pinned_at IS NOT NULL", me.id).Scan(&pinned); err != nil {
			t.Fatal(err)
		}
		if pinned != maxPinned {
			t.Fatalf("pinned = %d, want %d", pinned, maxPinned)
		}
		for _, id := range ids {
			if !e.conversation(t, me, id).Pinned {
				expectError(t, update(me, id, map[string]any{"pinned": true}), http.StatusConflict, "pin_limit_reached")
				return
			}
		}
	})

	t.Run("a pinned conversation deleted for the caller no longer counts toward the pin limit", func(t *testing.T) {
		me := e.user(t)
		ids := chats(t, me, 4)
		for _, id := range ids[:3] {
			decode[Conversation](t, update(me, id, map[string]any{"pinned": true}), http.StatusOK)
		}
		if rec := e.api.Delete("/chat/conversations/"+ids[0].String(), me.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		decode[Conversation](t, update(me, ids[3], map[string]any{"pinned": true}), http.StatusOK)
	})

	t.Run("a muted chat sends no push but still counts as unread, until the mute ends", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		pushesTo := func(u testUser) int {
			n := 0
			for _, p := range e.push.notices() {
				if p.Event == push.EventMessage && p.ConversationID != nil && *p.ConversationID == conversation.ID && slices.Contains(p.RecipientIDs, u.id) {
					n++
				}
			}
			return n
		}

		until := time.Now().Add(time.Hour)
		got := decode[Conversation](t, update(b, conversation.ID, map[string]any{"muted": true, "mutedUntil": until}), http.StatusOK)
		if !got.Muted || got.MutedUntil == nil {
			t.Fatalf("response = %+v, want muted until a time", got)
		}
		e.send(t, a, conversation.ID, "quiet")
		if n := pushesTo(b); n != 0 {
			t.Errorf("pushes while muted = %d, want 0", n)
		}
		if got := e.conversation(t, b, conversation.ID); got.UnreadCount != 1 {
			t.Errorf("unread while muted = %d, want 1", got.UnreadCount)
		}

		if _, err := e.pool.Exec(t.Context(), "UPDATE chat_members SET muted_until = NOW() - INTERVAL '1 second' WHERE conversation_id = $1 AND user_id = $2", conversation.ID, b.id); err != nil {
			t.Fatal(err)
		}
		if got := e.conversation(t, b, conversation.ID); got.Muted || got.MutedUntil != nil {
			t.Errorf("after the mute ended = %+v", got)
		}
		e.send(t, a, conversation.ID, "loud")
		if n := pushesTo(b); n != 1 {
			t.Errorf("pushes after the mute ended = %d, want 1", n)
		}
	})

	t.Run("a muted chat sends no push for reactions to the caller's messages", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		message := e.send(t, b, conversation.ID, "mine")
		decode[Conversation](t, update(b, conversation.ID, map[string]any{"muted": true}), http.StatusOK)

		e.react(t, a, message.ID, EmojiHeart)
		if got := e.reactionPushes(message.ID); len(got) != 0 {
			t.Errorf("reaction pushes while muted = %d, want 0", len(got))
		}
	})

	t.Run("a mute end in the past or without muting is invalid, and other members see nothing", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		expectError(t, update(a, conversation.ID, map[string]any{"muted": true, "mutedUntil": time.Now().Add(-time.Minute)}), http.StatusBadRequest, "invalid_input")
		expectError(t, update(a, conversation.ID, map[string]any{"mutedUntil": time.Now().Add(time.Hour)}), http.StatusBadRequest, "invalid_input")

		decode[Conversation](t, update(a, conversation.ID, map[string]any{"muted": true, "pinned": true}), http.StatusOK)
		if got := e.conversation(t, b, conversation.ID); got.Muted || got.Pinned {
			t.Errorf("the other member sees %+v", got)
		}
		expectError(t, update(e.user(t), conversation.ID, map[string]any{"pinned": true}), http.StatusNotFound, "not_found")
	})
}
