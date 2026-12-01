package chat

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) messageRows(t *testing.T, conversationID uuid.UUID) int {
	t.Helper()
	var rows int
	if err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM chat_messages WHERE conversation_id = $1", conversationID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestDeleteConversation(t *testing.T) {
	e := newTestEnv(t)

	t.Run("deleting for oneself hides the messages and the conversation until a new message", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		old := e.send(t, b, conversation.ID, "old")

		if rec := e.api.Delete("/chat/conversations/"+conversation.ID.String(), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
		}
		if items := e.history(t, a, conversation.ID, "").Items; len(items) != 0 {
			t.Errorf("history after delete = %d messages", len(items))
		}
		if listed(decode[conversationPage](t, e.api.Get("/chat/conversations?limit=50", a.bearer), http.StatusOK), conversation.ID) {
			t.Errorf("deleted conversation is still listed")
		}
		expectError(t, e.api.Get("/chat/messages/"+old.ID.String(), a.bearer), http.StatusNotFound, "not_found")
		if got := e.conversation(t, a, conversation.ID); got.ClearedSeq != old.Seq || got.UnreadCount != 0 {
			t.Errorf("conversation = cleared %d unread %d", got.ClearedSeq, got.UnreadCount)
		}
		if items := e.history(t, b, conversation.ID, "").Items; len(items) != 1 {
			t.Errorf("the other student lost messages: %d", len(items))
		}

		fresh := e.send(t, b, conversation.ID, "new")
		if !listed(decode[conversationPage](t, e.api.Get("/chat/conversations?limit=50", a.bearer), http.StatusOK), conversation.ID) {
			t.Errorf("a new message does not bring the conversation back")
		}
		if items := e.history(t, a, conversation.ID, "").Items; len(items) != 1 || items[0].ID != fresh.ID {
			t.Errorf("history = %+v", items)
		}
	})

	t.Run("deleting for both removes the conversation with its messages and images", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		image := e.pendingImage(t, b)
		decode[Message](t, e.rawSend(b, conversation.ID, uuid.New(), map[string]any{"attachmentIds": []uuid.UUID{image}}), http.StatusCreated)

		if rec := e.api.Delete("/chat/conversations/"+conversation.ID.String()+"?forEveryone=true", a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
		}
		for _, u := range []testUser{a, b} {
			expectError(t, e.api.Get("/chat/conversations/"+conversation.ID.String(), u.bearer), http.StatusNotFound, "not_found")
		}
		if rows := e.messageRows(t, conversation.ID); rows != 0 {
			t.Errorf("%d messages left", rows)
		}
		if status := e.mediaStatus(t, image); status != "deleting" {
			t.Errorf("image status = %s, want deleting", status)
		}
		if rec := e.api.Delete("/chat/conversations/"+conversation.ID.String()+"?forEveryone=true", b.bearer); rec.Code != http.StatusNoContent {
			t.Errorf("deleting again = %d, want 204", rec.Code)
		}
	})

	t.Run("a group cannot be deleted for everyone", func(t *testing.T) {
		owner := e.user(t)
		group := e.group(t, owner, "Lab", e.befriend(t, owner))
		expectError(t, e.api.Delete("/chat/conversations/"+group.ID.String()+"?forEveryone=true", owner.bearer), http.StatusBadRequest, "invalid_input")
	})

	t.Run("a student outside the conversation changes nothing", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		e.send(t, a, conversation.ID, "hi")
		stranger := e.user(t)

		if rec := e.api.Delete("/chat/conversations/"+conversation.ID.String()+"?forEveryone=true", stranger.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d", rec.Code)
		}
		if rows := e.messageRows(t, conversation.ID); rows != 1 {
			t.Errorf("messages = %d, want 1", rows)
		}
	})

	t.Run("deleting for both while the other student sends leaves no message behind", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		var wg sync.WaitGroup
		var sendStatus int
		wg.Go(func() { e.api.Delete("/chat/conversations/"+conversation.ID.String()+"?forEveryone=true", a.bearer) })
		wg.Go(func() {
			sendStatus = e.rawSend(b, conversation.ID, uuid.New(), map[string]any{"body": "wait"}).Code
		})
		wg.Wait()

		if sendStatus != http.StatusCreated && sendStatus != http.StatusNotFound {
			t.Errorf("send = %d", sendStatus)
		}
		if rows := e.messageRows(t, conversation.ID); rows != 0 {
			t.Errorf("%d messages outlived the conversation", rows)
		}
	})

	t.Run("deleting without a session returns 401", func(t *testing.T) {
		if rec := e.api.Delete("/chat/conversations/" + uuid.NewString()); rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})
}
