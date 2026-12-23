package meetups

import (
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func ftoa(f float64) string {
	return strconv.FormatFloat(f, 'f', 6, 64)
}

func TestJoinMeetup(t *testing.T) {
	e := newTestEnv(t)

	t.Run("joining shows the place and the chat, and joining again changes nothing", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		path := "/meetups/" + created.ID.String() + "/participation"
		for range 2 {
			m := decode[Meetup](t, e.api.Put(path, guest.bearer), http.StatusOK)
			if !m.Joined || m.ParticipantCount != 2 || m.Place == nil || len(m.Participants) != 2 || m.ConversationID == nil {
				t.Fatalf("expected the guest to take part, got %+v", m)
			}
		}
		joins := 0
		for _, c := range e.chat.callsFor(created.ID) {
			if c.join && c.userID == guest.id {
				joins++
			}
		}
		if joins != 1 {
			t.Errorf("the guest should join the chat once, joined %d times", joins)
		}
	})

	t.Run("a full meetup is refused, also when the last place is taken at once", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		path := "/meetups/" + created.ID.String() + "/participation"
		guests := []student{e.adult(t), e.adult(t), e.adult(t), e.adult(t)}
		codes := make([]int, len(guests))
		var wg sync.WaitGroup
		for i, g := range guests {
			wg.Go(func() { codes[i] = e.api.Put(path, g.bearer).Code })
		}
		wg.Wait()
		joined := 0
		for _, code := range codes {
			if code == http.StatusOK {
				joined++
			}
		}
		var count int
		if err := e.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM meetup_participants WHERE meetup_id = $1", created.ID).Scan(&count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if joined != 2 || count != 3 {
			t.Errorf("expected 2 guests in a meetup for 3, got %d joined and %d rows", joined, count)
		}
		expectError(t, e.api.Put(path, e.adult(t).bearer), http.StatusConflict, "meetup_full")
	})

	t.Run("a canceled meetup is closed", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.api.Delete("/meetups/"+created.ID.String(), author.bearer)
		expectError(t, e.api.Put("/meetups/"+created.ID.String()+"/participation", guest.bearer), http.StatusConflict, "meetup_closed")
	})

	t.Run("students under 18 cannot join", func(t *testing.T) {
		author := e.adult(t)
		young := time.Now().AddDate(-17, 0, 0)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		expectError(t, e.api.Put("/meetups/"+created.ID.String()+"/participation", e.student(t, &young).bearer), http.StatusForbidden, "adults_only")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Put("/meetups/" + uuid.NewString() + "/participation"); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

func TestLeaveMeetup(t *testing.T) {
	e := newTestEnv(t)

	t.Run("leaving frees the place and leaves the chat, and leaving again changes nothing", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		path := "/meetups/" + created.ID.String() + "/participation"
		decode[Meetup](t, e.api.Put(path, guest.bearer), http.StatusOK)
		for range 2 {
			if rec := e.api.Delete(path, guest.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("status %d, want 204: %s", rec.Code, rec.Body.String())
			}
		}
		m := decode[Meetup](t, e.api.Get("/meetups/"+created.ID.String(), author.bearer), http.StatusOK)
		if m.ParticipantCount != 1 {
			t.Errorf("expected only the author left, got %d", m.ParticipantCount)
		}
		leaves := 0
		for _, c := range e.chat.callsFor(created.ID) {
			if !c.join && c.userID == guest.id {
				leaves++
			}
		}
		if leaves != 1 {
			t.Errorf("the guest should leave the chat once, left %d times", leaves)
		}
	})

	t.Run("the author cannot leave their own meetup", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		expectError(t, e.api.Delete("/meetups/"+created.ID.String()+"/participation", author.bearer), http.StatusConflict, "author_cannot_leave")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Delete("/meetups/" + uuid.NewString() + "/participation"); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}
