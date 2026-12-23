package meetups

import (
	"net/http"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

type requestsOutput struct {
	Items      []MeetupJoinRequest `json:"items"`
	NextCursor *string             `json:"nextCursor"`
}

func TestListMeetupRequests(t *testing.T) {
	e := newTestEnv(t)

	t.Run("the author pages through waiting requests, earliest first, without blocked and declined students", func(t *testing.T) {
		author, first, second, blocked, declined := e.adult(t), e.adult(t), e.adult(t), e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		for _, s := range []student{first, blocked, declined, second} {
			e.ask(t, s, created.ID)
		}
		e.block(t, blocked.id, author.id)
		noContent(t, e.api.Delete(requestPath(created.ID, declined.id), author.bearer))

		path := "/meetups/" + created.ID.String() + "/requests?limit=1"
		page := decode[requestsOutput](t, e.api.Get(path, author.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].Student.ID != first.id || page.NextCursor == nil {
			t.Fatalf("first page = %+v", page)
		}
		page = decode[requestsOutput](t, e.api.Get(path+"&cursor="+*page.NextCursor, author.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].Student.ID != second.id || page.NextCursor != nil {
			t.Errorf("second page = %+v", page)
		}
		if n := e.meetup(t, author, created.ID).RequestCount; n != 2 {
			t.Errorf("requestCount = %d, want 2", n)
		}
		expectError(t, e.api.Put(participantPath(created.ID, blocked.id), author.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("another student does not see them, and a bad cursor is refused", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		path := "/meetups/" + created.ID.String() + "/requests"
		expectError(t, e.api.Get(path, guest.bearer), http.StatusNotFound, "not_found")
		expectError(t, e.api.Get(path+"?cursor=x", author.bearer), http.StatusBadRequest, "invalid_cursor")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Get("/meetups/" + uuid.NewString() + "/requests"); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

func TestDeclineMeetupRequest(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a decline is final and sends the guest nothing", func(t *testing.T) {
		author, guest := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.ask(t, guest, created.ID)
		for range 2 {
			noContent(t, e.api.Delete(requestPath(created.ID, guest.id), author.bearer))
		}
		if m := e.meetup(t, guest, created.ID); m.RequestStatus == nil || *m.RequestStatus != RequestRefused {
			t.Errorf("request status = %v, want refused", m.RequestStatus)
		}
		expectError(t, e.api.Put(participantPath(created.ID, guest.id), author.bearer), http.StatusNotFound, "not_found")
		for _, event := range []push.Event{push.EventMeetupRemoved, push.EventMeetupAccepted, push.EventMeetupCanceled} {
			if got := e.push.recipients(created.ID, event); len(got) != 0 {
				t.Errorf("a decline sent %s to %v", event, got)
			}
		}
	})

	t.Run("another student cannot decline", func(t *testing.T) {
		author, guest, other := e.adult(t), e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.ask(t, guest, created.ID)
		expectError(t, e.api.Delete(requestPath(created.ID, guest.id), other.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Delete(requestPath(uuid.New(), uuid.New())); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}
