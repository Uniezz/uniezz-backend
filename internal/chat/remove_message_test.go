package chat

import (
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestRemoveMessage(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a removed message becomes a tombstone every member sees, and its sender is returned once", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		message := e.send(t, a, conversation.ID, "reported")

		senderID, err := e.module.RemoveContent(t.Context(), "message", message.ID)
		if err != nil || senderID != a.id {
			t.Fatalf("RemoveMessage = %v, %v; want %v", senderID, err, a.id)
		}
		for _, u := range []testUser{a, b} {
			got := decode[Message](t, e.api.Get("/chat/messages/"+message.ID.String(), u.bearer), http.StatusOK)
			if got.DeletedAt == nil || got.Body != nil {
				t.Errorf("message seen by %v = %+v, want a tombstone", u.id, got)
			}
		}
		if got := e.conversation(t, b, conversation.ID); got.ChangeSeq <= message.ChangeSeq {
			t.Errorf("changeSeq = %d, did not move past %d", got.ChangeSeq, message.ChangeSeq)
		}

		senderID, err = e.module.RemoveContent(t.Context(), "message", message.ID)
		if err != nil || senderID != uuid.Nil {
			t.Errorf("removing again = %v, %v; want nil sender", senderID, err)
		}
	})

	t.Run("two removals at once return the sender to only one of them", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "reported")

		var wg sync.WaitGroup
		senders := make([]uuid.UUID, 2)
		for i := range senders {
			wg.Go(func() {
				id, err := e.module.RemoveContent(t.Context(), "message", message.ID)
				if err != nil {
					t.Errorf("RemoveMessage: %v", err)
				}
				senders[i] = id
			})
		}
		wg.Wait()
		if (senders[0] == a.id) == (senders[1] == a.id) {
			t.Errorf("senders = %v, want %v exactly once", senders, a.id)
		}
	})

	t.Run("an unknown message is not found", func(t *testing.T) {
		if _, err := e.module.RemoveContent(t.Context(), "message", uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}
