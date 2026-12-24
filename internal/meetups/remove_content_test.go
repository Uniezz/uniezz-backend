package meetups

import (
	"net/http"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestRemoveContent(t *testing.T) {
	e := newTestEnv(t)

	t.Run("removing a meetup tells everyone who goes or waits once, and archives its chat", func(t *testing.T) {
		author, going, asking := e.adult(t), e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.join(t, author, going, created.ID)
		e.ask(t, asking, created.ID)

		for i, want := range []uuid.UUID{author.id, uuid.Nil} {
			got, err := e.module.RemoveContent(t.Context(), reportTargetMeetup, created.ID)
			if err != nil || got != want {
				t.Fatalf("removal %d = %v, %v, want %v", i+1, got, err, want)
			}
		}
		got := e.push.recipients(created.ID, push.EventMeetupCanceled)
		if len(got) != 2 || !slices.Contains(got, going.id) || !slices.Contains(got, asking.id) {
			t.Errorf("canceled pushes went to %v, want the two guests once", got)
		}
		if n := e.chat.count(created.ID, uuid.Nil, chatArchive); n != 1 {
			t.Errorf("chat archived %d times, want 1", n)
		}
		expectError(t, e.api.Get("/meetups/"+created.ID.String(), going.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("removing a meetup that is over or canceled sends no push", func(t *testing.T) {
		author, going := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		ended, canceled := e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng))
		e.join(t, author, going, ended.ID)
		e.join(t, author, going, canceled.ID)
		e.exec(t, "UPDATE meetups SET starts_at = NOW() - INTERVAL '2 hours', ends_at = NOW() - INTERVAL '1 hour' WHERE id = $1", ended.ID)
		e.exec(t, "UPDATE meetups SET canceled_at = NOW() WHERE id = $1", canceled.ID)
		for _, id := range []uuid.UUID{ended.ID, canceled.ID} {
			if _, err := e.module.RemoveContent(t.Context(), reportTargetMeetup, id); err != nil {
				t.Fatalf("remove: %v", err)
			}
			if got := e.push.recipients(id, push.EventMeetupCanceled); len(got) != 0 {
				t.Errorf("canceled pushes went to %v, want nobody", got)
			}
		}
	})
}
