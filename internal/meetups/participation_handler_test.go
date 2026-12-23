package meetups

import (
	"net/http"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func ftoa(f float64) string {
	return strconv.FormatFloat(f, 'f', 6, 64)
}

func TestJoinMeetup(t *testing.T) {
	e := newTestEnv(t)

	t.Run("asking takes no place, shows nothing more and tells the author once", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, box := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		for range 2 {
			m := e.ask(t, guest, created.ID)
			if m.Joined || m.RequestStatus == nil || *m.RequestStatus != RequestPending || m.ParticipantCount != 1 ||
				m.Place != nil || m.ExactLatitude != nil || len(m.Participants) != 0 || m.ConversationID != nil || m.RequestCount != 0 {
				t.Fatalf("expected a waiting request and only the public part, got %+v", m)
			}
		}
		if got := e.push.recipients(created.ID, push.EventMeetupRequest); !slices.Equal(got, []uuid.UUID{author.id}) {
			t.Errorf("request pushes went to %v, want the author once", got)
		}
		if n := e.meetup(t, author, created.ID).RequestCount; n != 1 {
			t.Errorf("the author sees %d requests, want 1", n)
		}
		mine := decode[listOutput](t, e.api.Get("/meetups"+box, author.bearer), http.StatusOK).Items
		asked := decode[listOutput](t, e.api.Get("/meetups"+box, guest.bearer), http.StatusOK).Items
		if len(mine) != 1 || !mine[0].Mine || mine[0].RequestCount != 1 || len(asked) != 1 || asked[0].Mine || !asked[0].Requested || asked[0].RequestCount != 0 {
			t.Errorf("pins = %+v, %+v", mine, asked)
		}
	})

	t.Run("an official meetup shows its real place and is joined at once", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		c := meetupChange{Goal: "Lodowisko", Place: "Icemania", Latitude: lat, Longitude: lng, StartsAt: time.Now().Add(time.Hour), DurationMinutes: 60, Capacity: 5, Official: true}
		created, _, err := e.module.createMeetup(t.Context(), author.id, c)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if m := e.meetup(t, guest, created.ID); m.Place == nil || m.Latitude != lat || len(m.Participants) != 0 || m.ConversationID != nil {
			t.Errorf("expected the real place without the participants, got %+v", m)
		}
		if m := e.ask(t, guest, created.ID); !m.Joined || m.ParticipantCount != 2 || m.ConversationID == nil || m.RequestStatus != nil {
			t.Errorf("expected the guest to take part, got %+v", m)
		}
	})

	t.Run("a full, a canceled and a started meetup are refused", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		body := meetupBody(lat, lng)
		body["capacity"] = 2
		full := e.createMeetup(t, author, body)
		e.join(t, author, e.adult(t), full.ID)
		expectError(t, e.api.Put(participationPath(full.ID), e.adult(t).bearer), http.StatusConflict, "meetup_full")

		canceled := e.createMeetup(t, author, body)
		e.api.Delete("/meetups/"+canceled.ID.String(), author.bearer)
		expectError(t, e.api.Put(participationPath(canceled.ID), e.adult(t).bearer), http.StatusConflict, "meetup_closed")

		started := e.createMeetup(t, author, body)
		e.exec(t, "UPDATE meetups SET starts_at = NOW() - INTERVAL '1 minute' WHERE id = $1", started.ID)
		expectError(t, e.api.Put(participationPath(started.ID), e.adult(t).bearer), http.StatusConflict, "meetup_closed")
	})

	t.Run("students under 18 cannot ask", func(t *testing.T) {
		author := e.adult(t)
		young := time.Now().AddDate(-17, 0, 0)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		expectError(t, e.api.Put(participationPath(created.ID), e.student(t, &young).bearer), http.StatusForbidden, "adults_only")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Put(participationPath(uuid.New())); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

func TestAcceptMeetupRequest(t *testing.T) {
	e := newTestEnv(t)

	t.Run("accepting opens the place and the chat, and accepting again changes nothing", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.ask(t, guest, created.ID)
		for range 2 {
			m := decode[Meetup](t, e.api.Put(participantPath(created.ID, guest.id), author.bearer), http.StatusOK)
			if m.ParticipantCount != 2 || m.RequestCount != 0 {
				t.Fatalf("expected the guest in and no request left, got %+v", m)
			}
		}
		m := e.meetup(t, guest, created.ID)
		if !m.Joined || m.RequestStatus != nil || m.Place == nil || len(m.Participants) != 2 || m.ConversationID == nil {
			t.Errorf("expected the guest to take part, got %+v", m)
		}
		if n := e.chat.count(created.ID, guest.id, chatJoin); n != 1 {
			t.Errorf("the guest joined the chat %d times, want 1", n)
		}
		if got := e.push.recipients(created.ID, push.EventMeetupAccepted); !slices.Equal(got, []uuid.UUID{guest.id}) {
			t.Errorf("accepted pushes went to %v, want the guest once", got)
		}
	})

	t.Run("the last places are not given twice when accepted at once, and the rest keep waiting", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		guests := []student{e.adult(t), e.adult(t), e.adult(t), e.adult(t)}
		for _, g := range guests {
			e.ask(t, g, created.ID)
		}
		codes := make([]int, len(guests))
		var wg sync.WaitGroup
		for i, g := range guests {
			wg.Go(func() { codes[i] = e.api.Put(participantPath(created.ID, g.id), author.bearer).Code })
		}
		wg.Wait()
		accepted := 0
		for _, code := range codes {
			if code == http.StatusOK {
				accepted++
			}
		}
		m := e.meetup(t, author, created.ID)
		if accepted != 2 || m.ParticipantCount != 3 || m.RequestCount != 2 {
			t.Errorf("expected 2 accepted into a meetup for 3 and 2 waiting, got %d, %+v", accepted, m)
		}
	})

	t.Run("only the author accepts, and only a student who asks", func(t *testing.T) {
		author, guest, other := e.adult(t), e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.ask(t, guest, created.ID)
		expectError(t, e.api.Put(participantPath(created.ID, guest.id), guest.bearer), http.StatusNotFound, "not_found")
		expectError(t, e.api.Put(participantPath(created.ID, other.id), author.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("after the start a request is refused and cannot be accepted", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.ask(t, guest, created.ID)
		e.exec(t, "UPDATE meetups SET starts_at = NOW() - INTERVAL '1 minute' WHERE id = $1", created.ID)
		expectError(t, e.api.Put(participantPath(created.ID, guest.id), author.bearer), http.StatusConflict, "meetup_closed")
		if m := e.meetup(t, guest, created.ID); m.RequestStatus == nil || *m.RequestStatus != RequestRefused {
			t.Errorf("request status = %v, want refused", m.RequestStatus)
		}
		if n := e.meetup(t, author, created.ID).RequestCount; n != 0 {
			t.Errorf("the author still sees %d requests", n)
		}
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Put(participantPath(uuid.New(), uuid.New())); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

func TestRemoveMeetupParticipant(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a removed student loses the place and the chat and cannot ask again", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.join(t, author, guest, created.ID)
		for range 2 {
			noContent(t, e.api.Delete(participantPath(created.ID, guest.id), author.bearer))
		}
		m := e.meetup(t, guest, created.ID)
		if m.Joined || m.Place != nil || m.RequestStatus == nil || *m.RequestStatus != RequestRefused {
			t.Errorf("expected the public part and a refusal, got %+v", m)
		}
		if n := e.chat.count(created.ID, guest.id, chatLeave); n != 1 {
			t.Errorf("the guest left the chat %d times, want 1", n)
		}
		if got := e.push.recipients(created.ID, push.EventMeetupRemoved); !slices.Equal(got, []uuid.UUID{guest.id}) {
			t.Errorf("removed pushes went to %v, want the guest once", got)
		}
		expectError(t, e.api.Put(participationPath(created.ID), guest.bearer), http.StatusConflict, "request_refused")
	})

	t.Run("only the author removes, and never themselves", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.join(t, author, guest, created.ID)
		expectError(t, e.api.Delete(participantPath(created.ID, author.id), guest.bearer), http.StatusNotFound, "not_found")
		expectError(t, e.api.Delete(participantPath(created.ID, author.id), author.bearer), http.StatusConflict, "author_cannot_leave")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Delete(participantPath(uuid.New(), uuid.New())); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

func TestLeaveMeetup(t *testing.T) {
	e := newTestEnv(t)

	t.Run("leaving frees the place, tells the author once and lets the student ask again", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.join(t, author, guest, created.ID)
		for range 2 {
			noContent(t, e.api.Delete(participationPath(created.ID), guest.bearer))
		}
		if n := e.meetup(t, author, created.ID).ParticipantCount; n != 1 {
			t.Errorf("expected only the author left, got %d", n)
		}
		if n := e.chat.count(created.ID, guest.id, chatLeave); n != 1 {
			t.Errorf("the guest left the chat %d times, want 1", n)
		}
		if got := e.push.recipients(created.ID, push.EventMeetupLeft); !slices.Equal(got, []uuid.UUID{author.id}) {
			t.Errorf("left pushes went to %v, want the author once", got)
		}
		if m := e.ask(t, guest, created.ID); m.RequestStatus == nil || *m.RequestStatus != RequestPending {
			t.Errorf("expected a new request, got %+v", m)
		}
	})

	t.Run("a waiting request is withdrawn without a push, a refusal stays", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.ask(t, guest, created.ID)
		noContent(t, e.api.Delete(participationPath(created.ID), guest.bearer))
		if m := e.meetup(t, guest, created.ID); m.RequestStatus != nil {
			t.Errorf("request status = %v, want none", *m.RequestStatus)
		}
		if got := e.push.recipients(created.ID, push.EventMeetupLeft); len(got) != 0 {
			t.Errorf("a withdrawn request was announced to %v", got)
		}
		e.ask(t, guest, created.ID)
		noContent(t, e.api.Delete(requestPath(created.ID, guest.id), author.bearer))
		noContent(t, e.api.Delete(participationPath(created.ID), guest.bearer))
		expectError(t, e.api.Put(participationPath(created.ID), guest.bearer), http.StatusConflict, "request_refused")
	})

	t.Run("the author cannot leave their own meetup", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		expectError(t, e.api.Delete(participationPath(created.ID), author.bearer), http.StatusConflict, "author_cannot_leave")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Delete(participationPath(uuid.New())); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}
