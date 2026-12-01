package chat

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) rawEdit(u testUser, messageID uuid.UUID, body string) *httptest.ResponseRecorder {
	return e.api.Patch("/chat/messages/"+messageID.String(), u.bearer, map[string]any{"body": body})
}

func TestEditMessage(t *testing.T) {
	e := newTestEnv(t)

	t.Run("the author changes the text, everyone sees editedAt and the change syncs", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		message := e.send(t, a, conversation.ID, "exam at 10")
		if message.EditedAt != nil {
			t.Fatalf("a new message has editedAt %v", message.EditedAt)
		}

		got := decode[Message](t, e.rawEdit(a, message.ID, " exam at <b>11</b> "), http.StatusOK)
		if got.Body == nil || *got.Body != "exam at 11" || got.EditedAt == nil || got.ChangeSeq <= message.ChangeSeq {
			t.Fatalf("edited = %+v", got)
		}
		seen := decode[Message](t, e.api.Get("/chat/messages/"+message.ID.String(), b.bearer), http.StatusOK)
		if seen.Body == nil || *seen.Body != "exam at 11" || seen.EditedAt == nil {
			t.Errorf("recipient sees %+v", seen)
		}
		changed := e.history(t, b, conversation.ID, "changedAfter="+strconv.FormatInt(message.ChangeSeq, 10))
		if len(changed.Items) != 1 || changed.Items[0].ID != message.ID {
			t.Errorf("catch-up = %+v", changed.Items)
		}
	})

	t.Run("sending the current text again changes nothing", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "same")
		got := decode[Message](t, e.rawEdit(a, message.ID, "same"), http.StatusOK)
		if got.EditedAt != nil || got.ChangeSeq != message.ChangeSeq {
			t.Errorf("message = %+v", got)
		}
	})

	t.Run("a new link in the text replaces the preview, and removing it drops the preview", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "see https://one.example")
		links := func() []string {
			rows, err := e.pool.Query(t.Context(), "SELECT url FROM chat_message_links WHERE message_id = $1", message.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var urls []string
			for rows.Next() {
				var u string
				if err := rows.Scan(&u); err != nil {
					t.Fatal(err)
				}
				urls = append(urls, u)
			}
			return urls
		}

		decode[Message](t, e.rawEdit(a, message.ID, "see https://two.example"), http.StatusOK)
		if got := links(); len(got) != 1 || got[0] != "https://two.example" {
			t.Errorf("links = %v", got)
		}
		decode[Message](t, e.rawEdit(a, message.ID, "no link now"), http.StatusOK)
		if got := links(); len(got) != 0 {
			t.Errorf("links = %v, want none", got)
		}
	})

	t.Run("only the author may edit, and only live text messages", func(t *testing.T) {
		a, b := e.friends(t)
		outsider := e.user(t)
		conversation := e.direct(t, a, b)
		message := e.send(t, a, conversation.ID, "hi")
		poll := e.sendPoll(t, a, conversation.ID, pollBody("Yes", "No"))

		expectError(t, e.rawEdit(b, message.ID, "hacked"), http.StatusForbidden, "forbidden")
		expectError(t, e.rawEdit(outsider, message.ID, "hacked"), http.StatusNotFound, "not_found")
		expectError(t, e.rawEdit(a, poll.ID, "text"), http.StatusBadRequest, "invalid_input")
		expectError(t, e.rawEdit(a, message.ID, ""), http.StatusBadRequest, "invalid_input")

		forwarded := decode[Message](t, e.rawSend(b, conversation.ID, uuid.New(), map[string]any{"forwardOfId": message.ID}), http.StatusCreated)
		expectError(t, e.rawEdit(b, forwarded.ID, "changed"), http.StatusBadRequest, "invalid_input")

		if rec := e.api.Delete("/chat/messages/"+message.ID.String(), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d", rec.Code)
		}
		expectError(t, e.rawEdit(a, message.ID, "back"), http.StatusNotFound, "not_found")
	})

	t.Run("a pending request cannot gain a link by an edit", func(t *testing.T) {
		sender, recipient := e.user(t), e.user(t)
		request := e.request(t, sender, recipient)
		first := e.history(t, sender, request.ID, "").Items[0]
		expectError(t, e.rawEdit(sender, first.ID, "see https://example.com"), http.StatusConflict, "request_pending")
		decode[Message](t, e.rawEdit(sender, first.ID, "hello there"), http.StatusOK)
	})

	t.Run("editing needs a session", func(t *testing.T) {
		if rec := e.api.Patch("/chat/messages/"+uuid.NewString(), map[string]any{"body": "x"}); rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})
}
