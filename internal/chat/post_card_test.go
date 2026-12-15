package chat

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func cardBody(itemType CardType, id uuid.UUID) map[string]any {
	return map[string]any{"card": map[string]any{"itemType": itemType, "itemId": id}}
}

func TestSendCard(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a shared post resolves live for the reader, with a fixed body", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		postID := e.cards.add(CardPost, "Free tutoring")

		sent := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardPost, postID)), http.StatusCreated)
		if sent.Kind != MessagePost || sent.Body == nil || *sent.Body != "Shared a post" || sent.Card == nil || sent.Card.ItemID != postID {
			t.Fatalf("message = %+v", sent)
		}
		got := e.message(t, b, sent.ID).Card
		if !got.Available || got.Title == nil || *got.Title != "Free tutoring" || got.Subtitle == nil {
			t.Errorf("card = %+v", got)
		}
		if p := got.Post; p == nil || p.Type != "question" || p.LikesCount != 4 || p.CommentsCount != 2 ||
			p.Author.FirstName == nil || *p.Author.FirstName != "Jan" || p.Author.UniversityID != "umcs" {
			t.Errorf("post = %+v", got.Post)
		}
		if got.Course != nil || got.Notes != nil || got.Profile != nil {
			t.Errorf("a post card carries another type's details: %+v", got)
		}
	})

	t.Run("courses and notes resolve through study", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		for _, itemType := range []CardType{CardCourse, CardNotes} {
			id := e.cards.add(itemType, "Calculus")
			sent := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(itemType, id)), http.StatusCreated)
			got := e.message(t, b, sent.ID).Card
			if !got.Available || *got.Title != "Calculus" {
				t.Errorf("%s card = %+v", itemType, got)
			}
			switch itemType {
			case CardCourse:
				if c := got.Course; c == nil || c.UniversityID != "umcs" || c.Difficulty != 3 || c.RatingAverage != 4.5 || c.RatingCount != 2 || got.Notes != nil {
					t.Errorf("course = %+v, notes = %+v", got.Course, got.Notes)
				}
			case CardNotes:
				if n := got.Notes; n == nil || n.Type != "exam" || n.CourseName != "Analysis" || n.UniversityID != "umcs" || got.Course != nil {
					t.Errorf("notes = %+v, course = %+v", got.Notes, got.Course)
				}
			}
		}
	})

	t.Run("a deleted item or one hidden from the reader is unavailable without data", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		gone := e.cards.add(CardPost, "Old post")
		hidden := e.cards.add(CardNotes, "Notes", b.id)
		first := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardPost, gone)), http.StatusCreated)
		second := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardNotes, hidden)), http.StatusCreated)
		e.cards.remove(gone)

		for _, id := range []uuid.UUID{first.ID, second.ID} {
			got := e.message(t, b, id).Card
			if got.Available || got.Title != nil || got.Subtitle != nil || got.ImageURL != nil ||
				got.Post != nil || got.Course != nil || got.Notes != nil || got.Profile != nil {
				t.Errorf("card = %+v, want unavailable and empty", got)
			}
		}
	})

	t.Run("an item the sender cannot see is not found", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		hidden := e.cards.add(CardPost, "Hidden", a.id)
		expectError(t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardPost, hidden)), http.StatusNotFound, "not_found")
		expectError(t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardCourse, uuid.New())), http.StatusNotFound, "not_found")
	})

	t.Run("a page without cards asks neither feed nor study", func(t *testing.T) {
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		e.send(t, a, conversation.ID, "plain text")
		before := e.cards.callCount()

		e.history(t, b, conversation.ID, "")
		if after := e.cards.callCount(); after != before {
			t.Errorf("card lookups = %d, want none", after-before)
		}
	})
}

func (e *testEnv) onboard(t *testing.T, u testUser, programme string) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, "UPDATE users SET onboarded_at = NOW(), first_name = 'Anna', last_name = 'Nowak' WHERE id = $1", u.id); err != nil {
		t.Fatalf("onboard: %v", err)
	}
	if programme == "" {
		return
	}
	_, err := e.pool.Exec(ctx, `
		INSERT INTO student_programmes (user_id, faculty_name, programme_name, is_primary)
		VALUES ($1, 'WMFiI', $2, TRUE)`, u.id, programme)
	if err != nil {
		t.Fatalf("add programme: %v", err)
	}
}

func TestShareProfile(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a shared profile shows the name and primary programme to the reader", func(t *testing.T) {
		a, b := e.friends(t)
		student := e.user(t)
		e.onboard(t, student, "Informatyka")
		conversation := e.direct(t, a, b)

		sent := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, student.id)), http.StatusCreated)
		if sent.Kind != MessagePost || sent.Body == nil || *sent.Body != "Shared a profile" {
			t.Fatalf("message = %+v", sent)
		}
		got := e.message(t, b, sent.ID).Card
		if !got.Available || got.Title == nil || *got.Title != "Anna Nowak" || got.Subtitle == nil || *got.Subtitle != "Informatyka" || got.ImageURL != nil {
			t.Errorf("card = %+v", got)
		}
		if p := got.Profile; p == nil || p.UniversityID != "umcs" || p.Programme == nil || *p.Programme != "Informatyka" || p.AvatarURL != nil {
			t.Errorf("profile = %+v", got.Profile)
		}
	})

	t.Run("a student without a programme has no subtitle", func(t *testing.T) {
		a, b := e.friends(t)
		student := e.user(t)
		e.onboard(t, student, "")
		conversation := e.direct(t, a, b)

		sent := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, student.id)), http.StatusCreated)
		if got := e.message(t, b, sent.ID).Card; !got.Available || got.Subtitle != nil || got.Profile == nil || got.Profile.Programme != nil {
			t.Errorf("card = %+v", got)
		}
	})

	t.Run("a student without names is shown by username", func(t *testing.T) {
		a, b := e.friends(t)
		student := e.user(t)
		username := "shared" + uuid.NewString()[:8]
		if _, err := e.pool.Exec(context.Background(), `
			UPDATE users SET onboarded_at = NOW(), first_name = NULL, last_name = NULL, username = $2 WHERE id = $1`,
			student.id, username); err != nil {
			t.Fatal(err)
		}
		conversation := e.direct(t, a, b)

		sent := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, student.id)), http.StatusCreated)
		if got := e.message(t, b, sent.ID).Card; !got.Available || got.Title == nil || *got.Title != "@"+username {
			t.Errorf("card = %+v, want @%s", got, username)
		}
	})

	t.Run("the profile is unavailable to a reader blocked with the student and after a ban", func(t *testing.T) {
		a, b := e.friends(t)
		blocked, banned := e.user(t), e.user(t)
		e.onboard(t, blocked, "Informatyka")
		e.onboard(t, banned, "Informatyka")
		conversation := e.direct(t, a, b)
		first := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, blocked.id)), http.StatusCreated)
		second := decode[Message](t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, banned.id)), http.StatusCreated)

		e.block(t, blocked, b)
		if _, err := e.pool.Exec(context.Background(), "UPDATE users SET banned_at = NOW() WHERE id = $1", banned.id); err != nil {
			t.Fatalf("ban: %v", err)
		}

		for _, id := range []uuid.UUID{first.ID, second.ID} {
			got := e.message(t, b, id).Card
			if got.Available || got.Title != nil || got.Subtitle != nil || got.Profile != nil {
				t.Errorf("card = %+v, want unavailable and empty", got)
			}
		}
		if got := e.message(t, a, first.ID).Card; !got.Available {
			t.Errorf("the sender is not blocked and still sees the card, got %+v", got)
		}
	})

	t.Run("a profile the sender cannot see is not found", func(t *testing.T) {
		a, b := e.friends(t)
		blocker, unfinished := e.user(t), e.user(t)
		e.onboard(t, blocker, "Informatyka")
		e.block(t, blocker, a)
		conversation := e.direct(t, a, b)

		expectError(t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, blocker.id)), http.StatusNotFound, "not_found")
		expectError(t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, unfinished.id)), http.StatusNotFound, "not_found")
		expectError(t, e.rawSend(a, conversation.ID, uuid.New(), cardBody(CardProfile, uuid.New())), http.StatusNotFound, "not_found")
	})

	t.Run("a shared profile can be forwarded", func(t *testing.T) {
		a, b := e.friends(t)
		c := e.user(t)
		e.connect(t, b, c)
		student := e.user(t)
		e.onboard(t, student, "Informatyka")
		first := e.direct(t, a, b)
		second := e.direct(t, b, c)
		sent := decode[Message](t, e.rawSend(a, first.ID, uuid.New(), cardBody(CardProfile, student.id)), http.StatusCreated)

		forwarded := decode[Message](t, e.rawSend(b, second.ID, uuid.New(), map[string]any{"forwardOfId": sent.ID}), http.StatusCreated)
		if got := e.message(t, c, forwarded.ID).Card; got == nil || !got.Available || got.ItemID != student.id {
			t.Errorf("card = %+v", got)
		}
	})
}
