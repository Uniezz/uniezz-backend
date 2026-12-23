package meetups

import (
	"net/http"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestRemindRequests(t *testing.T) {
	e := newTestEnv(t)

	t.Run("the author is reminded once, and not of a request sent inside the last two hours", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		waiting, fresh, answered := e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng))
		for _, m := range []Meetup{waiting, fresh, answered} {
			e.ask(t, guest, m.ID)
			e.exec(t, "UPDATE meetups SET starts_at = NOW() + INTERVAL '1 hour' WHERE id = $1", m.ID)
		}
		e.exec(t, "UPDATE meetup_requests SET created_at = NOW() - INTERVAL '3 hours' WHERE meetup_id = ANY($1)", []uuid.UUID{waiting.ID, answered.ID})
		noContent(t, e.api.Delete(requestPath(answered.ID, guest.id), author.bearer))

		for range 2 {
			if err := e.module.remindRequests(t.Context(), RemindRequestsArgs{}); err != nil {
				t.Fatalf("remind: %v", err)
			}
		}
		if got := e.push.recipients(waiting.ID, push.EventMeetupRequestsWaiting); !slices.Equal(got, []uuid.UUID{author.id}) {
			t.Errorf("reminders went to %v, want the author once", got)
		}
		for _, id := range []uuid.UUID{fresh.ID, answered.ID} {
			if got := e.push.recipients(id, push.EventMeetupRequestsWaiting); len(got) != 0 {
				t.Errorf("an unneeded reminder went to %v", got)
			}
		}
	})
}

func TestArchiveChats(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a chat is archived once, 48 hours after the end or the cancellation", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		ended, canceled, recent := e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng))
		e.exec(t, "UPDATE meetups SET starts_at = NOW() - INTERVAL '51 hours', ends_at = NOW() - INTERVAL '49 hours' WHERE id = $1", ended.ID)
		e.exec(t, "UPDATE meetups SET canceled_at = NOW() - INTERVAL '49 hours' WHERE id = $1", canceled.ID)
		e.exec(t, "UPDATE meetups SET starts_at = NOW() - INTERVAL '49 hours', ends_at = NOW() - INTERVAL '47 hours' WHERE id = $1", recent.ID)

		for range 2 {
			if err := e.module.archiveChats(t.Context(), ArchiveChatsArgs{}); err != nil {
				t.Fatalf("archive: %v", err)
			}
		}
		for id, want := range map[uuid.UUID]int{ended.ID: 1, canceled.ID: 1, recent.ID: 0} {
			if got := e.chat.count(id, uuid.Nil, chatArchive); got != want {
				t.Errorf("chat archived %d times, want %d", got, want)
			}
		}
		if m := e.meetup(t, author, ended.ID); m.ConversationID != nil {
			t.Error("an archived chat is still linked")
		}
	})

	t.Run("canceling tells everyone who goes or waits, and archives at once only a chat with the author alone", func(t *testing.T) {
		author, going, asking := e.adult(t), e.adult(t), e.adult(t)
		lat, lng, _ := area()
		shared, alone := e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng))
		e.join(t, author, going, shared.ID)
		e.ask(t, asking, shared.ID)
		for _, id := range []uuid.UUID{shared.ID, shared.ID, alone.ID} {
			noContent(t, e.api.Delete("/meetups/"+id.String(), author.bearer))
		}
		got := e.push.recipients(shared.ID, push.EventMeetupCanceled)
		if len(got) != 2 || !slices.Contains(got, going.id) || !slices.Contains(got, asking.id) {
			t.Errorf("canceled pushes went to %v, want the two guests once", got)
		}
		if a, b := e.chat.count(shared.ID, uuid.Nil, chatArchive), e.chat.count(alone.ID, uuid.Nil, chatArchive); a != 0 || b != 1 {
			t.Errorf("chats archived %d and %d times, want 0 and 1", a, b)
		}
		expectError(t, e.api.Put(participantPath(shared.ID, asking.id), author.bearer), http.StatusConflict, "meetup_closed")
	})
}
