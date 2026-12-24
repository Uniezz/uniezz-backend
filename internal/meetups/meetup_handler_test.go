package meetups

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

// area returns a random spot far from other tests' meetups, and a box around it.
func area() (float64, float64, string) {
	lat := -60 + rand.Float64()*120
	lng := -170 + rand.Float64()*340
	box := "?minLatitude=" + ftoa(lat-0.05) + "&maxLatitude=" + ftoa(lat+0.05) +
		"&minLongitude=" + ftoa(lng-0.05) + "&maxLongitude=" + ftoa(lng+0.05)
	return lat, lng, box
}

func TestCreateMeetup(t *testing.T) {
	e := newTestEnv(t)

	t.Run("the author takes part, sees the real place and joins the chat", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		m := e.createMeetup(t, author, meetupBody(lat, lng))
		if !m.Joined || m.ParticipantCount != 1 || m.Place == nil || m.ExactLatitude == nil || *m.ExactLatitude != lat {
			t.Errorf("the author should take part and see the real place: %+v", m)
		}
		if m.Latitude == lat && m.Longitude == lng {
			t.Error("the public point should not be the real place")
		}
		if calls := e.chat.callsFor(m.ID); len(calls) != 1 || calls[0].kind != chatJoin || calls[0].userID != author.id {
			t.Errorf("the author should join the chat, got %+v", calls)
		}
	})

	t.Run("students without a birth date or under 18 cannot create one", func(t *testing.T) {
		young := time.Now().AddDate(-17, 0, 0)
		for _, s := range []student{e.student(t, nil), e.student(t, &young)} {
			lat, lng, _ := area()
			expectError(t, e.api.Post("/meetups", s.bearer, meetupBody(lat, lng)), http.StatusForbidden, "adults_only")
		}
	})

	t.Run("a sixth meetup that has not ended is refused", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		for range maxActive {
			e.createMeetup(t, author, meetupBody(lat, lng))
		}
		expectError(t, e.api.Post("/meetups", author.bearer, meetupBody(lat, lng)), http.StatusConflict, "too_many_meetups")
	})

	t.Run("a start in the past or more than 92 days ahead is refused", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		for _, startsAt := range []time.Time{time.Now().Add(-time.Minute), time.Now().Add(93 * 24 * time.Hour)} {
			body := meetupBody(lat, lng)
			body["startsAt"] = startsAt.UTC().Format(time.RFC3339)
			expectError(t, e.api.Post("/meetups", author.bearer, body), http.StatusBadRequest, "invalid_input")
		}
	})

	t.Run("a student's meetup has at most 20 places, an official one at most 500", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		body := meetupBody(lat, lng)
		body["capacity"] = 21
		expectError(t, e.api.Post("/meetups", author.bearer, body), http.StatusBadRequest, "invalid_input")

		c := meetupChange{Goal: "Sylwester", Place: "Plac Litewski", Latitude: lat, Longitude: lng, StartsAt: time.Now().Add(time.Hour), DurationMinutes: 60, Capacity: 500, Official: true}
		created, _, err := e.module.createMeetup(t.Context(), author.id, c)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if created.Capacity != 500 {
			t.Errorf("capacity = %d, want 500", created.Capacity)
		}
		c.Capacity = 501
		if _, _, err := e.module.createMeetup(t.Context(), author.id, c); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("repeating the request with the same key returns the same meetup", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		key := "Idempotency-Key: " + uuid.NewString()
		first := decode[Meetup](t, e.api.Post("/meetups", author.bearer, key, meetupBody(lat, lng)), http.StatusCreated)
		rec := e.api.Post("/meetups", author.bearer, key, meetupBody(lat, lng))
		again := decode[Meetup](t, rec, http.StatusCreated)
		if again.ID != first.ID || rec.Header().Get("Idempotent-Replayed") != "true" {
			t.Errorf("expected the first meetup replayed, got %s (replayed %q)", again.ID, rec.Header().Get("Idempotent-Replayed"))
		}
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		lat, lng, _ := area()
		if rec := e.api.Post("/meetups", meetupBody(lat, lng)); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

func TestGetMeetup(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a student who does not take part sees neither the place nor the participants", func(t *testing.T) {
		author, other := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		m := decode[Meetup](t, e.api.Get("/meetups/"+created.ID.String(), other.bearer), http.StatusOK)
		if m.Joined || m.Place != nil || m.ExactLatitude != nil || len(m.Participants) != 0 || m.ConversationID != nil {
			t.Errorf("expected only the public part, got %+v", m)
		}
		if m.Author.ID != author.id || m.ParticipantCount != 1 {
			t.Errorf("expected the author and the count, got %+v", m)
		}
	})

	t.Run("a meetup of a blocked student is not found", func(t *testing.T) {
		author, other := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		created := e.createMeetup(t, author, meetupBody(lat, lng))
		e.block(t, author.id, other.id)
		expectError(t, e.api.Get("/meetups/"+created.ID.String(), other.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Get("/meetups/" + uuid.NewString()); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

type listOutput struct {
	Items []MeetupPin  `json:"items"`
	Cells []MeetupCell `json:"cells"`
}

func TestListMeetups(t *testing.T) {
	e := newTestEnv(t)

	t.Run("lists the box by start time without canceled meetups or blocked authors", func(t *testing.T) {
		viewer, author, blocked := e.adult(t), e.adult(t), e.adult(t)
		lat, lng, box := area()
		later := meetupBody(lat, lng)
		later["startsAt"] = time.Now().Add(5 * time.Hour).UTC().Format(time.RFC3339)
		second := e.createMeetup(t, author, later)
		first := e.createMeetup(t, author, meetupBody(lat, lng))
		canceled := e.createMeetup(t, author, meetupBody(lat, lng))
		if rec := e.api.Delete("/meetups/"+canceled.ID.String(), author.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("cancel: %d %s", rec.Code, rec.Body.String())
		}
		e.createMeetup(t, blocked, meetupBody(lat, lng))
		e.block(t, viewer.id, blocked.id)

		out := decode[listOutput](t, e.api.Get("/meetups"+box, viewer.bearer), http.StatusOK)
		if len(out.Items) != 2 || out.Items[0].ID != first.ID || out.Items[1].ID != second.ID || len(out.Cells) != 0 {
			t.Errorf("expected the two meetups by start time, got %+v", out)
		}
	})

	t.Run("an unverified student sees the map", func(t *testing.T) {
		author, viewer := e.adult(t), e.adult(t)
		e.exec(t, "UPDATE users SET verified_at = NULL, verified_by = NULL WHERE id = $1", viewer.id)
		lat, lng, box := area()
		m := e.createMeetup(t, author, meetupBody(lat, lng))

		out := decode[listOutput](t, e.api.Get("/meetups"+box, viewer.bearer), http.StatusOK)
		if len(out.Items) != 1 || out.Items[0].ID != m.ID {
			t.Errorf("expected the meetup, got %+v", out)
		}
	})

	t.Run("those who take part get the real place, others the public one", func(t *testing.T) {
		author, guest, other := e.adult(t), e.adult(t), e.adult(t)
		lat, lng, box := area()
		m := e.createMeetup(t, author, meetupBody(lat, lng))
		e.join(t, author, guest, m.ID)
		// so close to the real place that the public point is out of view
		tight := "?minLatitude=" + ftoa(lat-0.0001) + "&maxLatitude=" + ftoa(lat+0.0001) +
			"&minLongitude=" + ftoa(lng-0.0001) + "&maxLongitude=" + ftoa(lng+0.0001)
		for _, s := range []student{author, guest} {
			for _, view := range []string{box, tight} {
				out := decode[listOutput](t, e.api.Get("/meetups"+view, s.bearer), http.StatusOK)
				if len(out.Items) != 1 || out.Items[0].Latitude != lat || out.Items[0].Longitude != lng {
					t.Errorf("expected the real place, got %+v", out)
				}
			}
		}
		out := decode[listOutput](t, e.api.Get("/meetups"+box, other.bearer), http.StatusOK)
		if len(out.Items) != 1 || out.Items[0].Latitude != m.Latitude || out.Items[0].Longitude != m.Longitude {
			t.Errorf("expected the public point, got %+v", out)
		}
		if out := decode[listOutput](t, e.api.Get("/meetups"+tight, other.bearer), http.StatusOK); len(out.Items) != 0 {
			t.Errorf("the real place should not find the meetup for others, got %+v", out)
		}
	})

	t.Run("more than 500 meetups come back as grid cells", func(t *testing.T) {
		viewer, author := e.adult(t), e.adult(t)
		lat, lng, box := area()
		_, err := e.pool.Exec(context.Background(), `
			INSERT INTO meetups (author_id, goal, place, latitude, longitude, public_latitude, public_longitude, starts_at, ends_at, capacity)
			SELECT $1, 'Kawa', 'Costa', $2::float8, $3::float8, $2::float8 + (i % 20) * 0.001, $3::float8 + (i / 20) * 0.001, NOW() + INTERVAL '1 hour', NOW() + INTERVAL '2 hours', 4
			FROM generate_series(1, $4) i`, author.id, lat-0.01, lng-0.01, maxPins+1)
		if err != nil {
			t.Fatalf("insert meetups: %v", err)
		}
		out := decode[listOutput](t, e.api.Get("/meetups"+box, viewer.bearer), http.StatusOK)
		total := 0
		for _, c := range out.Cells {
			total += c.Count
		}
		if len(out.Items) != 0 || total != maxPins+1 {
			t.Errorf("expected cells counting %d meetups, got %d items and %d counted", maxPins+1, len(out.Items), total)
		}
	})

	t.Run("an empty box is refused", func(t *testing.T) {
		viewer := e.adult(t)
		expectError(t, e.api.Get("/meetups?minLatitude=51&maxLatitude=50&minLongitude=22&maxLongitude=23", viewer.bearer), http.StatusBadRequest, "invalid_input")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		_, _, box := area()
		if rec := e.api.Get("/meetups" + box); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}

func TestCancelMyMeetup(t *testing.T) {
	e := newTestEnv(t)

	t.Run("the author cancels, and canceling again changes nothing", func(t *testing.T) {
		author := e.adult(t)
		lat, lng, _ := area()
		m := e.createMeetup(t, author, meetupBody(lat, lng))
		for range 2 {
			if rec := e.api.Delete("/meetups/"+m.ID.String(), author.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("status %d, want 204: %s", rec.Code, rec.Body.String())
			}
		}
		got := decode[Meetup](t, e.api.Get("/meetups/"+m.ID.String(), author.bearer), http.StatusOK)
		if got.CanceledAt == nil {
			t.Error("expected canceledAt to be set")
		}
	})

	t.Run("another student's meetup is not found", func(t *testing.T) {
		author, other := e.adult(t), e.adult(t)
		lat, lng, _ := area()
		m := e.createMeetup(t, author, meetupBody(lat, lng))
		expectError(t, e.api.Delete("/meetups/"+m.ID.String(), other.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("without a session it is 401", func(t *testing.T) {
		if rec := e.api.Delete("/meetups/" + uuid.NewString()); rec.Code != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", rec.Code)
		}
	})
}
