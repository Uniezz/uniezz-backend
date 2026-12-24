package meetups

import (
	"net/http"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestCancelMeetups(t *testing.T) {
	e := newTestEnv(t)

	t.Run("cancels every meetup of the author that is not over, once, and nobody else's", func(t *testing.T) {
		author, other, guest := e.adult(t), e.adult(t), e.adult(t)
		lat, lng, _ := area()
		first, second := e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng))
		ended, others := e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, other, meetupBody(lat, lng))
		for _, id := range []uuid.UUID{first.ID, second.ID, ended.ID} {
			e.join(t, author, guest, id)
		}
		e.join(t, other, guest, others.ID)
		e.exec(t, "UPDATE meetups SET starts_at = NOW() - INTERVAL '2 hours', ends_at = NOW() - INTERVAL '1 hour' WHERE id = $1", ended.ID)
		// As on a ban, which hides the author before the meetups are canceled.
		e.exec(t, "UPDATE users SET banned_at = NOW() WHERE id = $1", author.id)

		for range 2 {
			if err := e.module.CancelMeetups(t.Context(), author.id); err != nil {
				t.Fatalf("cancel: %v", err)
			}
		}
		for _, id := range []uuid.UUID{first.ID, second.ID} {
			if got := e.push.recipients(id, push.EventMeetupCanceled); !slices.Equal(got, []uuid.UUID{guest.id}) {
				t.Errorf("canceled pushes went to %v, want the guest once", got)
			}
		}
		for _, id := range []uuid.UUID{ended.ID, others.ID} {
			if got := e.push.recipients(id, push.EventMeetupCanceled); len(got) != 0 {
				t.Errorf("canceled pushes went to %v, want nobody", got)
			}
		}
		if got := decode[Meetup](t, e.api.Get("/meetups/"+others.ID.String(), guest.bearer), http.StatusOK); got.CanceledAt != nil {
			t.Error("another student's meetup was canceled")
		}
	})
}
