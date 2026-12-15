package study

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) speaks(t *testing.T, s student, language string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET language = $2 WHERE id = $1", s.id, language); err != nil {
		t.Fatal(err)
	}
}

func (e *testEnv) translatedCourse(t *testing.T, author student) Course {
	t.Helper()
	course := e.ukrainianCourse(t, author)
	if err := e.module.translateCourse(context.Background(), TranslateCourseArgs{CourseID: course.ID}); err != nil {
		t.Fatalf("translate: %v", err)
	}
	return course
}

func TestReadTranslatedCourse(t *testing.T) {
	cases := []struct {
		name     string
		language string
		prefix   string
	}{
		{"a polish reader gets the polish translation", "pl", "[pl] "},
		{"an english reader gets the english translation", "en", "[en] "},
		{"a russian reader gets the russian translation", "ru", "[ru] "},
		{"a belarusian reader gets the russian translation", "be", "[ru] "},
		{"a german reader gets the english translation", "de", "[en] "},
		{"a ukrainian reader gets the original", "uk", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			course := e.translatedCourse(t, e.student(t))
			reader := e.student(t)
			e.speaks(t, reader, tc.language)

			got := decode[Course](t, e.api.Get("/study/courses/"+course.ID.String(), reader.bearer), http.StatusOK)
			if got.Name != tc.prefix+course.Name || got.Description != tc.prefix+ukrainianCourseText {
				t.Errorf("got %q / %q", got.Name, got.Description)
			}
		})
	}

	t.Run("the author always gets the original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		e.speaks(t, author, "pl")
		course := e.translatedCourse(t, author)
		path := "/study/courses/" + course.ID.String()

		if got := decode[Course](t, e.api.Get(path, author.bearer), http.StatusOK); got.Name != course.Name || got.Description != ukrainianCourseText {
			t.Errorf("get: %q / %q", got.Name, got.Description)
		}
		updated := decode[Course](t, e.api.Patch(path, author.bearer, map[string]any{"difficulty": 4}), http.StatusOK)
		if updated.Name != course.Name {
			t.Errorf("update: %q", updated.Name)
		}
		rated := decode[Course](t, e.api.Put(path+"/rating", author.bearer, map[string]any{"rating": 5}), http.StatusOK)
		if rated.Name != course.Name {
			t.Errorf("rate: %q", rated.Name)
		}
		listed := listed(t, e, "/study/courses?facultyId="+e.faculty.String(), author, course.ID, func(c Course) uuid.UUID { return c.ID })
		if listed.Description != ukrainianCourseText {
			t.Errorf("list: %q", listed.Description)
		}
	})

	t.Run("a course not translated yet comes as written", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.ukrainianCourse(t, e.student(t))
		reader := e.student(t)
		e.speaks(t, reader, "pl")

		if got := decode[Course](t, e.api.Get("/study/courses/"+course.ID.String(), reader.bearer), http.StatusOK); got.Name != course.Name {
			t.Errorf("got %q", got.Name)
		}
	})

	t.Run("lists, similar courses and ratings are translated and search matches the original", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.translatedCourse(t, e.student(t))
		reader := e.student(t)
		e.speaks(t, reader, "en")
		want := "[en] " + course.Name

		page := decode[itemPage[Course]](t, e.api.Get("/study/courses?facultyId="+e.faculty.String()+"&q="+url.QueryEscape("рівняння"), reader.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].Name != want {
			t.Errorf("list: %+v", page.Items)
		}
		similar := decode[itemPage[Course]](t, e.api.Get("/study/courses/similar?facultyId="+e.faculty.String()+"&name="+url.QueryEscape(course.Name), reader.bearer), http.StatusOK)
		if len(similar.Items) != 1 || similar.Items[0].Name != want {
			t.Errorf("similar: %+v", similar.Items)
		}
		rated := decode[Course](t, e.api.Put("/study/courses/"+course.ID.String()+"/rating", reader.bearer, map[string]any{"rating": 3}), http.StatusOK)
		if rated.Description != "[en] "+ukrainianCourseText {
			t.Errorf("rate: %q", rated.Description)
		}
	})

	t.Run("a guest gets the polish translation", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.translatedCourse(t, e.student(t))

		if got := decode[Course](t, e.api.Get("/study/courses/"+course.ID.String()), http.StatusOK); got.Name != "[pl] "+course.Name {
			t.Errorf("get: %q", got.Name)
		}
		page := decode[itemPage[Course]](t, e.api.Get("/study/courses?facultyId="+e.faculty.String()), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].Description != "[pl] "+ukrainianCourseText {
			t.Errorf("list: %+v", page.Items)
		}
	})

	t.Run("a course whose author left is translated for a guest", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.translatedCourse(t, e.student(t))
		if _, err := e.pool.Exec(context.Background(), "UPDATE courses SET author_id = NULL WHERE id = $1", course.ID); err != nil {
			t.Fatal(err)
		}

		if got := decode[Course](t, e.api.Get("/study/courses/"+course.ID.String()), http.StatusOK); got.Name != "[pl] "+course.Name {
			t.Errorf("get: %q", got.Name)
		}
	})
}

func TestReadTranslatedCourseFile(t *testing.T) {
	t.Run("readers get file titles in their language and the author the original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		e.speaks(t, author, "pl")
		course := e.course(t, author, nil)
		file := e.file(t, author, course.ID, ukrainianFileTitle)
		if file.Title != ukrainianFileTitle {
			t.Errorf("add: %q", file.Title)
		}
		if err := e.module.translateCourseFile(context.Background(), TranslateCourseFileArgs{FileID: file.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		reader := e.student(t)
		e.speaks(t, reader, "ru")
		want := "[ru] " + ukrainianFileTitle

		if got := decode[CourseFile](t, e.api.Get("/study/files/"+file.ID.String(), reader.bearer), http.StatusOK); got.Title != want {
			t.Errorf("get: %q", got.Title)
		}
		files := decode[itemPage[CourseFileSummary]](t, e.api.Get("/study/courses/"+course.ID.String()+"/files", reader.bearer), http.StatusOK)
		if len(files.Items) != 1 || files.Items[0].Title != want {
			t.Errorf("course files: %+v", files.Items)
		}
		found := decode[itemPage[CourseFileSummary]](t, e.api.Get("/study/files?facultyId="+e.faculty.String()+"&q="+url.QueryEscape("іспит"), reader.bearer), http.StatusOK)
		if len(found.Items) != 1 || found.Items[0].Title != want {
			t.Errorf("search: %+v", found.Items)
		}
		guest := decode[itemPage[CourseFileSummary]](t, e.api.Get("/study/courses/"+course.ID.String()+"/files"), http.StatusOK)
		if len(guest.Items) != 1 || guest.Items[0].Title != "[pl] "+ukrainianFileTitle {
			t.Errorf("guest: %+v", guest.Items)
		}

		if got := decode[CourseFile](t, e.api.Get("/study/files/"+file.ID.String(), author.bearer), http.StatusOK); got.Title != ukrainianFileTitle {
			t.Errorf("author get: %q", got.Title)
		}
		own := decode[itemPage[CourseFileSummary]](t, e.api.Get("/study/files?mine=true", author.bearer), http.StatusOK)
		if len(own.Items) != 1 || own.Items[0].Title != ukrainianFileTitle {
			t.Errorf("author search: %+v", own.Items)
		}
	})
}

func TestReadTranslatedCourseComment(t *testing.T) {
	t.Run("readers get comments in their language and the author the original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		e.speaks(t, author, "en")
		course := e.course(t, author, nil)
		c := e.comment(t, author, course.ID, ukrainianComment)
		if c.Content != ukrainianComment {
			t.Errorf("add: %q", c.Content)
		}
		if err := e.module.translateCourseComment(context.Background(), TranslateCourseCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		reader := e.student(t)
		e.speaks(t, reader, "en")
		path := "/study/courses/" + course.ID.String() + "/comments"

		if page := decode[itemPage[CourseComment]](t, e.api.Get(path, reader.bearer), http.StatusOK); len(page.Items) != 1 || page.Items[0].Content != "[en] "+ukrainianComment {
			t.Errorf("reader: %+v", page.Items)
		}
		if page := decode[itemPage[CourseComment]](t, e.api.Get(path), http.StatusOK); len(page.Items) != 1 || page.Items[0].Content != "[pl] "+ukrainianComment {
			t.Errorf("guest: %+v", page.Items)
		}
		if page := decode[itemPage[CourseComment]](t, e.api.Get(path, author.bearer), http.StatusOK); len(page.Items) != 1 || page.Items[0].Content != ukrainianComment {
			t.Errorf("author: %+v", page.Items)
		}
	})
}

func TestReadTranslatedProfessorReview(t *testing.T) {
	t.Run("readers get reviews in their language and the author the original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		e.speaks(t, author, "pl")
		professorID := e.professor(t)
		r := e.review(t, author, professorID, ukrainianReview)
		if err := e.module.translateProfessorReview(context.Background(), TranslateProfessorReviewArgs{ReviewID: r.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		reader := e.student(t)
		e.speaks(t, reader, "be")
		path := "/study/professors/" + professorID.String() + "/reviews"

		if page := decode[itemPage[ProfessorReview]](t, e.api.Get(path, reader.bearer), http.StatusOK); len(page.Items) != 1 || page.Items[0].Content != "[ru] "+ukrainianReview {
			t.Errorf("reader: %+v", page.Items)
		}
		if page := decode[itemPage[ProfessorReview]](t, e.api.Get(path), http.StatusOK); len(page.Items) != 1 || page.Items[0].Content != "[pl] "+ukrainianReview {
			t.Errorf("guest: %+v", page.Items)
		}
		if page := decode[itemPage[ProfessorReview]](t, e.api.Get(path, author.bearer), http.StatusOK); len(page.Items) != 1 || page.Items[0].Content != ukrainianReview {
			t.Errorf("author: %+v", page.Items)
		}
		again := e.review(t, author, professorID, ukrainianReview)
		if again.Content != ukrainianReview {
			t.Errorf("review again: %q", again.Content)
		}
	})
}
