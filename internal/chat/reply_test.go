package chat

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) reply(t *testing.T, u testUser, conversationID, replyToID uuid.UUID, text string) Message {
	t.Helper()
	return decode[Message](t, e.rawSend(u, conversationID, uuid.New(), map[string]any{"body": text, "replyToId": replyToID}), http.StatusCreated)
}

func TestReply(t *testing.T) {
	e := newTestEnv(t)

	t.Run("an answer shows the answered message to both students", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		original := e.send(t, a, conversation.ID, "Are you coming to the lecture?")

		answer := e.reply(t, b, conversation.ID, original.ID, "Yes")
		for _, viewer := range []testUser{a, b} {
			items := e.history(t, viewer, conversation.ID, "").Items
			if len(items) == 0 || items[0].ID != answer.ID {
				t.Fatalf("history = %+v", items)
			}
			r := items[0].ReplyTo
			if r == nil || r.ID != original.ID || !r.Available || r.Body == nil || *r.Body != "Are you coming to the lecture?" ||
				r.Sender == nil || r.Sender.ID == nil || *r.Sender.ID != a.id || r.Kind == nil || *r.Kind != MessageText {
				t.Errorf("replyTo for %s = %+v", viewer.id, r)
			}
		}
	})

	t.Run("a message of another conversation is rejected, a deleted or unknown one is not found", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.befriend(t, a)
		conversation := e.direct(t, a, b)
		other := e.direct(t, a, c)
		elsewhere := e.send(t, a, other.ID, "elsewhere")
		deleted := e.send(t, a, conversation.ID, "gone")
		if rec := e.api.Delete("/chat/messages/"+deleted.ID.String(), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d", rec.Code)
		}

		expectError(t, e.rawSend(a, conversation.ID, uuid.New(), map[string]any{"body": "hm", "replyToId": elsewhere.ID}), http.StatusBadRequest, "invalid_input")
		for _, id := range []uuid.UUID{deleted.ID, uuid.New()} {
			expectError(t, e.rawSend(a, conversation.ID, uuid.New(), map[string]any{"body": "hm", "replyToId": id}), http.StatusNotFound, "not_found")
		}
	})

	t.Run("an answered message deleted later shows as unavailable", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		original := e.send(t, a, conversation.ID, "typo")
		answer := e.reply(t, b, conversation.ID, original.ID, "what?")
		if rec := e.api.Delete("/chat/messages/"+original.ID.String(), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d", rec.Code)
		}

		got := decode[Message](t, e.api.Get("/chat/messages/"+answer.ID.String(), b.bearer), http.StatusOK)
		if got.ReplyTo == nil || got.ReplyTo.ID != original.ID || got.ReplyTo.Available || got.ReplyTo.Body != nil {
			t.Errorf("replyTo = %+v", got.ReplyTo)
		}
	})

	t.Run("an answer to a blocked student's message hides the answered message", func(t *testing.T) {
		owner := e.user(t)
		b, c := e.befriend(t, owner), e.befriend(t, owner)
		group := e.group(t, owner, "Seminar", b, c)
		original := e.send(t, c, group.ID, "my notes")
		answer := e.reply(t, b, group.ID, original.ID, "thanks")
		e.block(t, owner, c)

		got := decode[Message](t, e.api.Get("/chat/messages/"+answer.ID.String(), owner.bearer), http.StatusOK)
		if got.ReplyTo == nil || got.ReplyTo.Available || got.ReplyTo.Body != nil || got.ReplyTo.Sender != nil {
			t.Errorf("replyTo = %+v", got.ReplyTo)
		}
		expectError(t, e.rawSend(owner, group.ID, uuid.New(), map[string]any{"body": "?", "replyToId": original.ID}), http.StatusNotFound, "not_found")
	})
}
