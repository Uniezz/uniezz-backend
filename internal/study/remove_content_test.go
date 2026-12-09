package study

import (
	"context"
	"net/http"
	"testing"
)

func TestRemoveContent(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("removing another student's file deletes it, and a repeat is a no-op", func(t *testing.T) {
		owner, author := e.student(t), e.student(t)
		course := e.course(t, owner, nil)
		file := e.file(t, author, course.ID, "Leaked exam")

		if _, err := e.module.RemoveContent(ctx, "file", file.ID); err != nil {
			t.Fatalf("RemoveFile: %v", err)
		}
		if _, err := e.module.RemoveContent(ctx, "file", file.ID); err != nil {
			t.Fatalf("second RemoveFile must be a no-op: %v", err)
		}
		expectError(t, e.api.Get("/study/files/"+file.ID.String(), owner.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("removing another student's course takes its files and comments, and a repeat is a no-op", func(t *testing.T) {
		owner, other := e.student(t), e.student(t)
		course := e.course(t, owner, nil)
		e.file(t, other, course.ID, "Notes")
		decode[CourseComment](t, e.api.Post("/study/courses/"+course.ID.String()+"/comments", other.bearer, map[string]any{"content": "Hard"}), http.StatusCreated)

		if _, err := e.module.RemoveContent(ctx, "course", course.ID); err != nil {
			t.Fatalf("RemoveCourse: %v", err)
		}
		if _, err := e.module.RemoveContent(ctx, "course", course.ID); err != nil {
			t.Fatalf("second RemoveCourse must be a no-op: %v", err)
		}

		var left int
		if err := e.pool.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM courses WHERE id = $1)
			     + (SELECT count(*) FROM course_files WHERE course_id = $1)
			     + (SELECT count(*) FROM course_comments WHERE course_id = $1)`, course.ID).Scan(&left); err != nil {
			t.Fatal(err)
		}
		if left != 0 {
			t.Errorf("%d rows of the course are left", left)
		}
	})

	t.Run("a student still cannot delete another student's course", func(t *testing.T) {
		owner, other := e.student(t), e.student(t)
		course := e.course(t, owner, nil)

		e.api.Delete("/study/courses/"+course.ID.String(), other.bearer)
		decode[Course](t, e.api.Get("/study/courses/"+course.ID.String(), owner.bearer), http.StatusOK)
	})

	t.Run("removing a course comment deletes only it, and a repeat is a no-op", func(t *testing.T) {
		owner, author := e.student(t), e.student(t)
		course := e.course(t, owner, nil)
		path := "/study/courses/" + course.ID.String() + "/comments"
		removed := decode[CourseComment](t, e.api.Post(path, author.bearer, map[string]any{"content": "Rude"}), http.StatusCreated)
		kept := decode[CourseComment](t, e.api.Post(path, owner.bearer, map[string]any{"content": "Fine"}), http.StatusCreated)

		for range 2 {
			if _, err := e.module.RemoveContent(ctx, "course_comment", removed.ID); err != nil {
				t.Fatalf("RemoveCourseComment: %v", err)
			}
		}
		page := decode[itemPage[CourseComment]](t, e.api.Get(path, owner.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].ID != kept.ID {
			t.Fatalf("comments = %#v", page.Items)
		}
	})

	t.Run("removing a professor review deletes only it, and a repeat is a no-op", func(t *testing.T) {
		professorID := e.professor(t)
		viewer, author := e.student(t), e.student(t)
		path := "/study/professors/" + professorID.String() + "/review"
		removed := decode[ProfessorReview](t, e.api.Put(path, author.bearer, map[string]any{"content": "Rude"}), http.StatusOK)
		kept := decode[ProfessorReview](t, e.api.Put(path, viewer.bearer, map[string]any{"content": "Fine"}), http.StatusOK)

		for range 2 {
			if _, err := e.module.RemoveContent(ctx, "professor_review", removed.ID); err != nil {
				t.Fatalf("RemoveProfessorReview: %v", err)
			}
		}
		page := decode[itemPage[ProfessorReview]](t, e.api.Get(path+"s", viewer.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].ID != kept.ID {
			t.Fatalf("reviews = %#v", page.Items)
		}
	})
}
