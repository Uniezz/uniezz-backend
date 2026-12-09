package chat

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) forward(t *testing.T, u testUser, conversationID, messageID uuid.UUID) Message {
	t.Helper()
	return decode[Message](t, e.rawSend(u, conversationID, uuid.New(), map[string]any{"forwardOfId": messageID}), http.StatusCreated)
}

func (e *testEnv) mediaOwner(t *testing.T, id uuid.UUID) uuid.UUID {
	t.Helper()
	var owner uuid.UUID
	if err := e.pool.QueryRow(context.Background(), "SELECT owner_user_id FROM media WHERE id = $1", id).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	return owner
}

func TestForward(t *testing.T) {
	e := newTestEnv(t)

	t.Run("text with images is forwarded with copies of the images and the original author", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.befriend(t, b)
		from, to := e.direct(t, a, b), e.direct(t, b, c)
		image := e.pendingImage(t, a)
		original := decode[Message](t, e.rawSend(a, from.ID, uuid.New(), map[string]any{"body": "notes", "attachmentIds": []uuid.UUID{image}}), http.StatusCreated)

		forwarded := e.forward(t, b, to.ID, original.ID)
		if forwarded.Body == nil || *forwarded.Body != "notes" || len(forwarded.Attachments) != 1 {
			t.Fatalf("forwarded = %+v", forwarded)
		}
		copied := forwarded.Attachments[0].MediaID
		if copied == image || e.mediaOwner(t, copied) != b.id || e.mediaStatus(t, copied) != "ready" || e.mediaStatus(t, image) != "ready" {
			t.Errorf("copy %s of %s is not a separate ready image of the forwarder", copied, image)
		}

		seen := decode[Message](t, e.api.Get("/chat/messages/"+forwarded.ID.String(), c.bearer), http.StatusOK)
		if seen.Forward == nil || !seen.Forward.Available || seen.Forward.Sender == nil || seen.Forward.Sender.ID == nil || *seen.Forward.Sender.ID != a.id {
			t.Errorf("forward = %+v", seen.Forward)
		}
	})

	t.Run("a forwarded file keeps working after the original message is deleted", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.befriend(t, b)
		from, to := e.direct(t, a, b), e.direct(t, b, c)
		file := e.pendingFile(t, a, "Exam answers.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", 4096)
		original := decode[Message](t, e.rawSend(a, from.ID, uuid.New(), map[string]any{"attachmentIds": []uuid.UUID{file}}), http.StatusCreated)
		forwarded := e.forward(t, b, to.ID, original.ID)

		if rec := e.api.Delete("/chat/messages/"+original.ID.String(), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete original: %d %s", rec.Code, rec.Body.String())
		}
		if !e.media.wasDeleted(file) {
			t.Fatalf("original file %s was not released", file)
		}

		seen := decode[Message](t, e.api.Get("/chat/messages/"+forwarded.ID.String(), c.bearer), http.StatusOK)
		if len(seen.Attachments) != 1 {
			t.Fatalf("forwarded attachments = %+v", seen.Attachments)
		}
		att := seen.Attachments[0]
		if att.MediaID == file || att.FileName == nil || *att.FileName != "Exam answers.docx" || att.Size != 4096 || e.mediaStatus(t, att.MediaID) != "ready" {
			t.Errorf("forwarded attachment = %+v", att)
		}
	})

	t.Run("forwarding again with the same key returns the stored message", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.befriend(t, b)
		from, to := e.direct(t, a, b), e.direct(t, b, c)
		original := e.send(t, a, from.ID, "hi")
		key := uuid.New()

		first := decode[Message](t, e.rawSend(b, to.ID, key, map[string]any{"forwardOfId": original.ID}), http.StatusCreated)
		rec := e.rawSend(b, to.ID, key, map[string]any{"forwardOfId": original.ID})
		again := decode[Message](t, rec, http.StatusCreated)
		if again.ID != first.ID || rec.Header().Get("Idempotent-Replayed") != "true" {
			t.Errorf("replay = %s (replayed %q), want %s", again.ID, rec.Header().Get("Idempotent-Replayed"), first.ID)
		}
		expectError(t, e.rawSend(b, to.ID, key, map[string]any{"body": "hi"}), http.StatusUnprocessableEntity, "idempotency_key_reused")
	})

	t.Run("a forwarded message forwarded again keeps the first author", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.befriend(t, b)
		d := e.befriend(t, c)
		original := e.send(t, a, e.direct(t, a, b).ID, "rumour")
		once := e.forward(t, b, e.direct(t, b, c).ID, original.ID)
		twice := e.forward(t, c, e.direct(t, c, d).ID, once.ID)

		seen := decode[Message](t, e.api.Get("/chat/messages/"+twice.ID.String(), d.bearer), http.StatusOK)
		if seen.Forward == nil || seen.Forward.Sender == nil || *seen.Forward.Sender.ID != a.id {
			t.Errorf("forward = %+v", seen.Forward)
		}
	})

	t.Run("a message the forwarder cannot see is not found", func(t *testing.T) {
		a, b := e.friends(t)
		stranger := e.user(t)
		c := e.befriend(t, stranger)
		original := e.send(t, a, e.direct(t, a, b).ID, "private")

		expectError(t, e.rawSend(stranger, e.direct(t, stranger, c).ID, uuid.New(), map[string]any{"forwardOfId": original.ID}), http.StatusNotFound, "not_found")
	})

	t.Run("system messages and forwards with own content are rejected", func(t *testing.T) {
		owner := e.user(t)
		b := e.befriend(t, owner)
		group := e.group(t, owner, "Lab", b)
		system := e.history(t, owner, group.ID, "").Items[0]
		if system.Kind != MessageSystem {
			t.Fatalf("first message kind = %s", system.Kind)
		}
		text := e.send(t, b, group.ID, "hi")

		expectError(t, e.rawSend(owner, group.ID, uuid.New(), map[string]any{"forwardOfId": system.ID}), http.StatusBadRequest, "invalid_input")
		expectError(t, e.rawSend(owner, group.ID, uuid.New(), map[string]any{"forwardOfId": text.ID, "body": "extra"}), http.StatusBadRequest, "invalid_input")
	})

	t.Run("an original author blocked by the viewer is left out", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.befriend(t, b)
		original := e.send(t, a, e.direct(t, a, b).ID, "hello")
		forwarded := e.forward(t, b, e.direct(t, b, c).ID, original.ID)
		e.block(t, c, a)

		seen := decode[Message](t, e.api.Get("/chat/messages/"+forwarded.ID.String(), c.bearer), http.StatusOK)
		if seen.Forward == nil || !seen.Forward.Available || seen.Forward.Sender != nil {
			t.Errorf("forward = %+v", seen.Forward)
		}
	})
	t.Run("a banned original author is left out", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.befriend(t, b)
		original := e.send(t, a, e.direct(t, a, b).ID, "hello")
		forwarded := e.forward(t, b, e.direct(t, b, c).ID, original.ID)
		if _, err := e.pool.Exec(context.Background(), "UPDATE users SET banned_at = NOW() WHERE id = $1", a.id); err != nil {
			t.Fatalf("ban: %v", err)
		}

		seen := decode[Message](t, e.api.Get("/chat/messages/"+forwarded.ID.String(), c.bearer), http.StatusOK)
		if seen.Forward == nil || !seen.Forward.Available || seen.Forward.Sender != nil {
			t.Errorf("forward = %+v", seen.Forward)
		}
	})
}
