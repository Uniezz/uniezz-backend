package study

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
)

type guestFixture struct {
	author      student
	course      Course
	professorID uuid.UUID
}

func (e *testEnv) guestFixture(t *testing.T) guestFixture {
	t.Helper()
	author := e.student(t)
	course := e.course(t, author, nil)
	professorID := e.professor(t)
	coursePath := "/study/courses/" + course.ID.String()
	professorPath := "/study/professors/" + professorID.String()

	decode[Course](t, e.api.Put(coursePath+"/rating", author.bearer, map[string]any{"rating": 4}), http.StatusOK)
	decode[CourseComment](t, e.api.Post(coursePath+"/comments", author.bearer, map[string]any{"content": "Hard but fair."}), http.StatusCreated)
	decode[Professor](t, e.api.Put(professorPath+"/rating", author.bearer, map[string]any{"rating": 5}), http.StatusOK)
	decode[ProfessorReview](t, e.api.Put(professorPath+"/review", author.bearer, map[string]any{"content": "Clear lectures."}), http.StatusOK)
	return guestFixture{author: author, course: course, professorID: professorID}
}

func guestListed[T any](t *testing.T, e *testEnv, path string, headers []any, id uuid.UUID, idOf func(T) uuid.UUID) T {
	t.Helper()
	cursor := ""
	for range 500 {
		page := decode[itemPage[T]](t, e.api.Get(path+"&limit=50"+cursor, headers...), http.StatusOK)
		for _, item := range page.Items {
			if idOf(item) == id {
				return item
			}
		}
		if page.NextCursor == nil {
			break
		}
		cursor = "&cursor=" + url.QueryEscape(*page.NextCursor)
	}
	t.Fatalf("%s: %v not listed", path, id)
	var zero T
	return zero
}

func TestStudyReadsForGuests(t *testing.T) {
	e := newTestEnv(t)

	t.Run("courses come without the viewer's rating or ownership", func(t *testing.T) {
		f := e.guestFixture(t)
		courseID := func(c Course) uuid.UUID { return c.ID }

		got := decode[Course](t, e.api.Get("/study/courses/"+f.course.ID.String()), http.StatusOK)
		if got.ID != f.course.ID || got.IsMine || got.MyRating != nil || got.RatingCount != 1 {
			t.Errorf("course = %#v", got)
		}
		listed := guestListed(t, e, "/study/courses?facultyId="+e.faculty.String(), nil, f.course.ID, courseID)
		if listed.IsMine || listed.MyRating != nil {
			t.Errorf("listed course = %#v", listed)
		}
		similar := decode[struct{ Items []Course }](t, e.api.Get("/study/courses/similar?facultyId="+e.faculty.String()+"&name="+url.QueryEscape(f.course.Name)), http.StatusOK)
		if len(similar.Items) == 0 || similar.Items[0].ID != f.course.ID || similar.Items[0].IsMine || similar.Items[0].MyRating != nil {
			t.Errorf("similar = %#v", similar.Items)
		}
	})

	t.Run("courses keep the viewer's rating and ownership with a session", func(t *testing.T) {
		f := e.guestFixture(t)

		got := decode[Course](t, e.api.Get("/study/courses/"+f.course.ID.String(), f.author.bearer), http.StatusOK)
		if !got.IsMine || ratingOf(got.MyRating) != 4 {
			t.Errorf("course = %#v", got)
		}
		listed := guestListed(t, e, "/study/courses?facultyId="+e.faculty.String(), []any{f.author.bearer}, f.course.ID, func(c Course) uuid.UUID { return c.ID })
		if !listed.IsMine || ratingOf(listed.MyRating) != 4 {
			t.Errorf("listed course = %#v", listed)
		}
	})

	t.Run("professors come without the viewer's rating", func(t *testing.T) {
		f := e.guestFixture(t)

		got := decode[Professor](t, e.api.Get("/study/professors/"+f.professorID.String()), http.StatusOK)
		if got.MyRating != nil || got.RatingCount != 1 {
			t.Errorf("professor = %#v", got)
		}
		listed := guestListed(t, e, "/study/professors?universityId=wsei", nil, f.professorID, func(p Professor) uuid.UUID { return p.ID })
		if listed.MyRating != nil {
			t.Errorf("listed professor = %#v", listed)
		}
		withSession := decode[Professor](t, e.api.Get("/study/professors/"+f.professorID.String(), f.author.bearer), http.StatusOK)
		if ratingOf(withSession.MyRating) != 5 {
			t.Errorf("professor with session = %#v", withSession)
		}
	})

	t.Run("reviews and comments are not marked as the guest's own", func(t *testing.T) {
		f := e.guestFixture(t)
		reviews := "/study/professors/" + f.professorID.String() + "/reviews"
		comments := "/study/courses/" + f.course.ID.String() + "/comments"

		reviewPage := decode[itemPage[ProfessorReview]](t, e.api.Get(reviews), http.StatusOK)
		if len(reviewPage.Items) != 1 || reviewPage.Items[0].IsMine {
			t.Errorf("guest reviews = %#v", reviewPage.Items)
		}
		commentPage := decode[itemPage[CourseComment]](t, e.api.Get(comments), http.StatusOK)
		if len(commentPage.Items) != 1 || commentPage.Items[0].IsMine {
			t.Errorf("guest comments = %#v", commentPage.Items)
		}

		if page := decode[itemPage[ProfessorReview]](t, e.api.Get(reviews, f.author.bearer), http.StatusOK); len(page.Items) != 1 || !page.Items[0].IsMine {
			t.Errorf("author reviews = %#v", page.Items)
		}
		if page := decode[itemPage[CourseComment]](t, e.api.Get(comments, f.author.bearer), http.StatusOK); len(page.Items) != 1 || !page.Items[0].IsMine {
			t.Errorf("author comments = %#v", page.Items)
		}
	})

	t.Run("a banned student's comments stay hidden from guests", func(t *testing.T) {
		f := e.guestFixture(t)
		banned := e.student(t)
		comments := "/study/courses/" + f.course.ID.String() + "/comments"
		spam := decode[CourseComment](t, e.api.Post(comments, banned.bearer, map[string]any{"content": "Spam"}), http.StatusCreated)
		if _, err := e.pool.Exec(context.Background(), "UPDATE users SET banned_at = NOW() WHERE id = $1", banned.id); err != nil {
			t.Fatal(err)
		}

		page := decode[itemPage[CourseComment]](t, e.api.Get(comments), http.StatusOK)
		for _, c := range page.Items {
			if c.ID == spam.ID {
				t.Errorf("banned comment listed for a guest: %#v", c)
			}
		}
	})

	t.Run("files are listed without author or download link", func(t *testing.T) {
		f := e.guestFixture(t)
		file := e.file(t, f.author, f.course.ID, "Midterm "+uuid.NewString()[:8])

		page := decode[itemPage[CourseFileSummary]](t, e.api.Get("/study/courses/"+f.course.ID.String()+"/files"), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].ID != file.ID || page.Items[0].AuthorID != nil || page.Items[0].URL != nil {
			t.Errorf("guest course files = %#v", page.Items)
		}
		searched := guestListed(t, e, "/study/files?facultyId="+e.faculty.String(), nil, file.ID, func(c CourseFileSummary) uuid.UUID { return c.ID })
		if searched.AuthorID != nil || searched.URL != nil {
			t.Errorf("guest searched file = %#v", searched)
		}
	})

	t.Run("files keep author and download link with a session", func(t *testing.T) {
		f := e.guestFixture(t)
		file := e.file(t, f.author, f.course.ID, "Midterm "+uuid.NewString()[:8])

		page := decode[itemPage[CourseFileSummary]](t, e.api.Get("/study/courses/"+f.course.ID.String()+"/files", f.author.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].ID != file.ID || page.Items[0].AuthorID == nil || *page.Items[0].AuthorID != f.author.id || page.Items[0].URL == nil {
			t.Errorf("course files = %#v", page.Items)
		}
	})

	t.Run("a guest asking for their own files gets an empty list", func(t *testing.T) {
		f := e.guestFixture(t)
		e.file(t, f.author, f.course.ID, "Midterm "+uuid.NewString()[:8])

		page := decode[itemPage[CourseFileSummary]](t, e.api.Get("/study/files?mine=true"), http.StatusOK)
		if len(page.Items) != 0 || page.NextCursor != nil {
			t.Errorf("guest mine = %#v", page)
		}
	})

	t.Run("downloading a file still needs a session", func(t *testing.T) {
		f := e.guestFixture(t)
		file := e.file(t, f.author, f.course.ID, "Midterm "+uuid.NewString()[:8])

		expectError(t, e.api.Get("/study/files/"+file.ID.String()), http.StatusUnauthorized, "unauthorized")
	})

	t.Run("an invalid token is 401 instead of the guest response", func(t *testing.T) {
		f := e.guestFixture(t)

		expectError(t, e.api.Get("/study/courses/"+f.course.ID.String(), "Authorization: Bearer not-a-token"), http.StatusUnauthorized, "unauthorized")
	})
}
