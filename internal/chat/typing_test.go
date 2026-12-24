package chat

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) typing(t *testing.T, u testUser, conversationID uuid.UUID) {
	t.Helper()
	if rec := e.api.Post("/chat/conversations/"+conversationID.String()+"/typing", u.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("typing = %d: %s", rec.Code, rec.Body.String())
	}
}

func typingEvents(s *subscriber) int {
	n := 0
	for _, name := range eventNames(s) {
		if name == string(eventTyping) {
			n++
		}
	}
	return n
}

func TestTyping(t *testing.T) {
	e := newTestEnv(t)

	t.Run("typing reaches the other members once per three seconds, not the typist", func(t *testing.T) {
		owner := e.user(t)
		b, c := e.befriend(t, owner), e.befriend(t, owner)
		group := e.group(t, owner, "Lab", b, c)
		streamOwner, streamB, streamC := e.subscribe(t, owner), e.subscribe(t, b), e.subscribe(t, c)
		eventNames(streamOwner)
		eventNames(streamB)
		eventNames(streamC)

		e.typing(t, owner, group.ID)
		e.typing(t, owner, group.ID)

		if got := []int{typingEvents(streamOwner), typingEvents(streamB), typingEvents(streamC)}; !slices.Equal(got, []int{0, 1, 1}) {
			t.Errorf("typing events (owner, b, c) = %v, want [0 1 1]", got)
		}
	})

	t.Run("the event names the student who types", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		stream := e.subscribe(t, b)
		eventNames(stream)

		e.typing(t, a, conversation.ID)
		_, data, _ := strings.Cut(string(<-stream.events), "data: ")
		var got typingEvent
		if err := json.Unmarshal([]byte(data), &got); err != nil {
			t.Fatal(err)
		}
		if got.UserID != a.id || got.Student.ID == nil || *got.Student.ID != a.id || got.Student.FirstName == nil || *got.Student.FirstName != "Jan" {
			t.Errorf("typing event = %+v", got)
		}
	})

	t.Run("a message request not yet accepted does not show typing", func(t *testing.T) {
		sender, recipient := e.user(t), e.user(t)
		request := e.request(t, sender, recipient)
		stream := e.subscribe(t, recipient)
		eventNames(stream)

		e.typing(t, sender, request.ID)
		if n := typingEvents(stream); n != 0 {
			t.Errorf("recipient got %d typing events", n)
		}
	})

	t.Run("a stranger is not found and a missing session is 401", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		expectError(t, e.api.Post("/chat/conversations/"+conversation.ID.String()+"/typing", e.user(t).bearer), http.StatusNotFound, "not_found")
		if rec := e.api.Post("/chat/conversations/" + conversation.ID.String() + "/typing"); rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})
}
