package chat

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/study"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type cardMedia struct {
	media.Module
}

func (cardMedia) URLOf(_ context.Context, ref media.Ref) (string, error) {
	return "https://media.test/" + ref.ObjectKey, nil
}

func (m cardMedia) URLOrNil(ctx context.Context, ref *media.Ref) *string {
	if ref == nil {
		return nil
	}
	url, _ := m.URLOf(ctx, *ref)
	return &url
}

type cardItems struct {
	university                              string
	posts, courses, notes, photos, profiles []uuid.UUID
}

func (e *testEnv) readyMedia(t *testing.T, owner testUser, kind media.Kind, contentType string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := e.pool.Exec(context.Background(), `
		INSERT INTO media (id, owner_user_id, kind, object_key, content_type, size_bytes, status)
		VALUES ($1, $2, $3, $4, $5, 10, 'ready')`, id, owner.id, kind, string(kind)+"/"+id.String(), contentType)
	if err != nil {
		t.Fatalf("insert media: %v", err)
	}
	return id
}

func (e *testEnv) realItems(t *testing.T, author testUser, n int) cardItems {
	t.Helper()
	ctx := context.Background()
	items := cardItems{university: "t-" + uuid.NewString()[:8]}

	_, err := e.pool.Exec(ctx, "INSERT INTO universities (id, name, auth_type, position) VALUES ($1, 'Uczelnia Testowa', 'OTP', 1000)", items.university)
	if err != nil {
		t.Fatalf("insert university: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM universities WHERE id = $1", items.university)
	})
	var facultyID uuid.UUID
	err = e.pool.QueryRow(ctx, `
		INSERT INTO university_faculties (university_id, name, address, latitude, longitude, position)
		VALUES ($1, $2, 'ul. Testowa 1', 51.2, 22.5, 1000) RETURNING id`, items.university, "Wydział "+uuid.NewString()[:8]).Scan(&facultyID)
	if err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM university_faculties WHERE id = $1", facultyID)
	})

	for range n {
		var postID uuid.UUID
		err := e.pool.QueryRow(ctx, `
			INSERT INTO feed_posts (author_id, university_id, type, title, content)
			VALUES ($1, 'umcs', 'question', 'Shared post', 'A question worth sharing') RETURNING id`, author.id).Scan(&postID)
		if err != nil {
			t.Fatalf("insert post: %v", err)
		}
		t.Cleanup(func() {
			_, _ = e.pool.Exec(context.Background(), "DELETE FROM feed_post_media WHERE post_id = $1", postID)
			_, _ = e.pool.Exec(context.Background(), "DELETE FROM feed_posts WHERE id = $1", postID)
		})
		imageID := e.readyMedia(t, author, media.KindFeed, "image/jpeg")
		if _, err := e.pool.Exec(ctx, "INSERT INTO feed_post_media (post_id, position, media_id) VALUES ($1, 0, $2)", postID, imageID); err != nil {
			t.Fatalf("attach image: %v", err)
		}
		items.posts = append(items.posts, postID)

		var courseID uuid.UUID
		err = e.pool.QueryRow(ctx, `
			INSERT INTO courses (author_id, name, description, difficulty, university_id, faculty_id)
			VALUES ($1, $2, 'Limits and derivatives.', 3, $3, $4) RETURNING id`,
			author.id, "Calculus "+uuid.NewString()[:8], items.university, facultyID).Scan(&courseID)
		if err != nil {
			t.Fatalf("insert course: %v", err)
		}
		t.Cleanup(func() {
			_, _ = e.pool.Exec(context.Background(), "DELETE FROM course_files WHERE course_id = $1", courseID)
			_, _ = e.pool.Exec(context.Background(), "DELETE FROM courses WHERE id = $1", courseID)
		})
		items.courses = append(items.courses, courseID)

		for _, contentType := range []string{"application/pdf", "image/png"} {
			var fileID uuid.UUID
			err = e.pool.QueryRow(ctx, `
				INSERT INTO course_files (course_id, media_id, author_id, title, file_type)
				VALUES ($1, $2, $3, 'Exam 2025', 'exam') RETURNING id`,
				courseID, e.readyMedia(t, author, media.KindExam, contentType), author.id).Scan(&fileID)
			if err != nil {
				t.Fatalf("insert notes: %v", err)
			}
			if contentType == "image/png" {
				items.photos = append(items.photos, fileID)
			} else {
				items.notes = append(items.notes, fileID)
			}
		}

		student := e.user(t)
		e.onboard(t, student, "Informatyka")
		items.profiles = append(items.profiles, student.id)
	}
	return items
}

func (e *testEnv) shareAll(t *testing.T, sender testUser, conversationID uuid.UUID, items cardItems) {
	t.Helper()
	groups := []struct {
		itemType CardType
		ids      []uuid.UUID
	}{
		{CardPost, items.posts}, {CardCourse, items.courses}, {CardNotes, items.notes},
		{CardNotes, items.photos}, {CardProfile, items.profiles},
	}
	for _, g := range groups {
		for _, id := range g.ids {
			e.cards.mu.Lock()
			e.cards.items[id] = fakeCard{itemType: g.itemType, title: "item", hidden: map[uuid.UUID]bool{}}
			e.cards.mu.Unlock()
			decode[Message](t, e.rawSend(sender, conversationID, uuid.New(), cardBody(g.itemType, id)), http.StatusCreated)
			if _, err := e.pool.Exec(context.Background(), "DELETE FROM rate_limits WHERE key = $1", "chat-send:"+sender.id.String()); err != nil {
				t.Fatalf("reset send limit: %v", err)
			}
		}
	}
}

func TestCardQueries(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	spans := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	pool, err := database.NewPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)
	posts, err := feed.New(pool, cardMedia{}, nil, nil, translate.Client{}, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("feed.New: %v", err)
	}
	courses, err := study.New(pool, cardMedia{}, nil, nil, translate.Client{}, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("study.New: %v", err)
	}
	real, err := New(pool, e.media, posts, courses, nil, e.push, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	real.now = func() time.Time { return e.now }

	page := func(t *testing.T, n int) ([]Message, cardItems, int) {
		t.Helper()
		a, b := e.friends(t)
		conversation := e.direct(t, a, b)
		items := e.realItems(t, a, n)
		e.shareAll(t, a, conversation.ID, items)

		reqCtx, parent := otel.Tracer("test").Start(ctx, "GET messages")
		messages, _, _, err := real.listMessages(reqCtx, messageQuery{ViewerID: b.id, ConversationID: conversation.ID, Limit: 50})
		parent.End()
		if err != nil {
			t.Fatalf("listMessages: %v", err)
		}
		queries := 0
		for _, s := range spans.GetSpans() {
			if s.Parent.SpanID() == parent.SpanContext().SpanID() {
				queries++
			}
		}
		return messages, items, queries
	}

	t.Run("a page with cards of every type runs the same number of queries for 2 or 8 cards of each", func(t *testing.T) {
		small, _, few := page(t, 2)
		large, _, many := page(t, 8)
		if len(small) != 10 || len(large) != 40 {
			t.Fatalf("pages hold %d and %d messages, want 10 and 40", len(small), len(large))
		}
		if few == 0 || few != many {
			t.Errorf("queries = %d for 2 cards of each type and %d for 8, want the same", few, many)
		}
	})

	t.Run("every real card type is available with its details, and notes have an image only when they are a photo", func(t *testing.T) {
		messages, items, _ := page(t, 1)
		byItem := map[uuid.UUID]*SharedCard{}
		for _, m := range messages {
			if m.Card != nil {
				byItem[m.Card.ItemID] = m.Card
			}
		}
		post := byItem[items.posts[0]]
		if post == nil || !post.Available || post.Post == nil || post.Post.Type != "question" || post.Post.Author.UniversityID != "umcs" || post.ImageURL == nil {
			t.Errorf("post card = %+v", post)
		}
		course := byItem[items.courses[0]]
		if course == nil || !course.Available || course.Course == nil || course.Course.Difficulty != 3 || course.Course.UniversityID != items.university {
			t.Errorf("course card = %+v", course)
		}
		pdf, photo := byItem[items.notes[0]], byItem[items.photos[0]]
		if pdf == nil || !pdf.Available || pdf.Notes == nil || pdf.Notes.Type != study.FileType("exam") || pdf.ImageURL != nil {
			t.Errorf("pdf card = %+v", pdf)
		}
		if photo == nil || !photo.Available || photo.Notes == nil || photo.ImageURL == nil {
			t.Errorf("photo card = %+v", photo)
		}
		profile := byItem[items.profiles[0]]
		if profile == nil || !profile.Available || profile.Profile == nil || profile.Profile.Programme == nil {
			t.Errorf("profile card = %+v", profile)
		}
	})
}
