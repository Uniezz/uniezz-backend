package chat

import (
	"net/http"
	"testing"
)

func TestOpenConnectionChat(t *testing.T) {
	e := newTestEnv(t)

	systemEvents := func(t *testing.T, u testUser, conversation Conversation) []any {
		t.Helper()
		var events []any
		for _, m := range e.history(t, u, conversation.ID, "").Items {
			if m.Kind == MessageSystem {
				events = append(events, m.Payload["event"])
			}
		}
		return events
	}

	t.Run("a new connection opens their chat with one connected message both students see", func(t *testing.T) {
		a, b := e.friends(t)
		if err := e.module.OpenConnectionChat(t.Context(), a.id, b.id); err != nil {
			t.Fatal(err)
		}
		if rows := e.conversationRows(t, a, b); rows != 1 {
			t.Fatalf("conversations = %d, want 1", rows)
		}
		conversation := e.direct(t, b, a)
		for _, u := range []testUser{a, b} {
			if got := systemEvents(t, u, conversation); len(got) != 1 || got[0] != string(systemConnected) {
				t.Errorf("system messages seen by %v = %v, want [connected]", u.id, got)
			}
		}
		if got := e.conversation(t, b, conversation.ID); got.UnreadCount != 1 || got.Status == nil || *got.Status != StatusApproved {
			t.Errorf("conversation for b = %+v, want one unread and approved", got)
		}
	})

	t.Run("a pending request becomes their chat, and connecting again adds another message", func(t *testing.T) {
		a, b := e.user(t), e.user(t)
		request := e.request(t, a, b)
		e.connect(t, a, b)
		for range 2 {
			if err := e.module.OpenConnectionChat(t.Context(), b.id, a.id); err != nil {
				t.Fatal(err)
			}
		}
		if rows := e.conversationRows(t, a, b); rows != 1 {
			t.Fatalf("conversations = %d, want 1", rows)
		}
		if got := systemEvents(t, a, request); len(got) != 2 {
			t.Errorf("system messages = %v, want two connected", got)
		}
		if got := decode[Conversation](t, e.api.Get("/chat/conversations/"+request.ID.String(), b.bearer), http.StatusOK); *got.Status != StatusApproved {
			t.Errorf("status = %v, want approved", *got.Status)
		}
	})
}
