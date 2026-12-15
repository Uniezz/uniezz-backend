package study

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

const (
	ukrainianCourseName = "Диференціальні рівняння"
	ukrainianCourseText = "Лекції про похідні, інтеграли та їхнє застосування в економіці."
)

var courseNumber atomic.Int64

func (e *testEnv) ukrainianCourse(t *testing.T, author student) Course {
	t.Helper()
	name := ukrainianCourseName + " " + strconv.FormatInt(courseNumber.Add(1), 10)
	return e.course(t, author, map[string]any{"name": name, "description": ukrainianCourseText})
}

func (e *testEnv) courseTranslations(t *testing.T, courseID uuid.UUID) map[string]courseText {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT language, name, description FROM course_translations WHERE course_id = $1", courseID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]courseText{}
	for rows.Next() {
		var lang string
		var tr courseText
		if err := rows.Scan(&lang, &tr.Name, &tr.Description); err != nil {
			t.Fatal(err)
		}
		out[lang] = tr
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *testEnv) sourceLanguage(t *testing.T, table string, id uuid.UUID) (*string, bool) {
	t.Helper()
	var lang *string
	var translated bool
	err := e.pool.QueryRow(context.Background(), "SELECT language, translated_at IS NOT NULL FROM "+table+" WHERE id = $1", id).Scan(&lang, &translated)
	if err != nil {
		t.Fatal(err)
	}
	return lang, translated
}

func (e *testEnv) translationJobs(t *testing.T, kind, key string, id uuid.UUID) int {
	t.Helper()
	var n int
	err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM jobs WHERE kind = $1 AND payload->>$2 = $3", kind, key, id.String()).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTranslateCourse(t *testing.T) {
	ctx := context.Background()
	kind := TranslateCourseArgs{}.Kind()

	t.Run("creating a course queues its translation", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.ukrainianCourse(t, e.student(t))

		if n := e.translationJobs(t, kind, "courseId", course.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("a course is translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.ukrainianCourse(t, e.student(t))

		if err := e.module.translateCourse(ctx, TranslateCourseArgs{CourseID: course.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		got := e.courseTranslations(t, course.ID)
		if len(got) != 3 {
			t.Fatalf("translations = %v, want pl, en, ru", got)
		}
		if got["pl"].Name != "[pl] "+course.Name || got["pl"].Description != "[pl] "+ukrainianCourseText {
			t.Errorf("pl = %+v", got["pl"])
		}
		if _, ok := got["uk"]; ok {
			t.Error("the source language was translated")
		}
		lang, translated := e.sourceLanguage(t, "courses", course.ID)
		if lang == nil || *lang != "uk" || !translated {
			t.Errorf("language = %v, translated = %v", lang, translated)
		}
	})

	t.Run("a retry does not pay again for languages already stored", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.ukrainianCourse(t, e.student(t))

		e.words.failOn = translate.English
		if err := e.module.translateCourse(ctx, TranslateCourseArgs{CourseID: course.ID}); err == nil {
			t.Fatal("translate: want an error while google is down")
		}
		if _, translated := e.sourceLanguage(t, "courses", course.ID); translated {
			t.Error("a failed course was marked translated")
		}

		e.words.failOn = ""
		e.words.calls = nil
		if err := e.module.translateCourse(ctx, TranslateCourseArgs{CourseID: course.ID}); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := e.words.targets(); slices.Contains(got, translate.Polish) {
			t.Errorf("retry translated %v, pl was already stored", got)
		}
		if got := e.courseTranslations(t, course.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("a translation of old text is not stored after an edit", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.ukrainianCourse(t, e.student(t))

		stored, err := e.module.translations.saveCourse(ctx, course.ID, courseText{Name: "old", Description: "old text"}, "pl", courseText{Name: "x", Description: "y"})
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		if stored || len(e.courseTranslations(t, course.ID)) != 0 {
			t.Error("a translation of text the course no longer has was stored")
		}
	})

	t.Run("editing the description drops translations and queues a new one", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		course := e.ukrainianCourse(t, author)
		if err := e.module.translateCourse(ctx, TranslateCourseArgs{CourseID: course.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		decode[Course](t, e.api.Patch("/study/courses/"+course.ID.String(), author.bearer, map[string]any{"description": "Новий опис курсу про інтеграли."}), http.StatusOK)

		if got := e.courseTranslations(t, course.ID); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if _, translated := e.sourceLanguage(t, "courses", course.ID); translated {
			t.Error("an edited course is still marked translated")
		}
		if n := e.translationJobs(t, kind, "courseId", course.ID); n != 2 {
			t.Errorf("jobs = %d, want 2", n)
		}
	})

	t.Run("editing only the difficulty or sending the same text keeps translations", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		course := e.ukrainianCourse(t, author)
		if err := e.module.translateCourse(ctx, TranslateCourseArgs{CourseID: course.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		decode[Course](t, e.api.Patch("/study/courses/"+course.ID.String(), author.bearer, map[string]any{"difficulty": 5, "name": course.Name}), http.StatusOK)

		if got := e.courseTranslations(t, course.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
		if n := e.translationJobs(t, kind, "courseId", course.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("another student's edit does not drop translations", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.ukrainianCourse(t, e.student(t))
		if err := e.module.translateCourse(ctx, TranslateCourseArgs{CourseID: course.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		expectError(t, e.api.Patch("/study/courses/"+course.ID.String(), e.student(t).bearer, map[string]any{"description": "Інший опис."}), http.StatusNotFound, "not_found")

		if got := e.courseTranslations(t, course.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("a removed course needs no translation", func(t *testing.T) {
		e := newTestEnv(t)
		course := e.ukrainianCourse(t, e.student(t))
		if _, err := e.module.RemoveContent(ctx, "course", course.ID); err != nil {
			t.Fatalf("remove: %v", err)
		}

		if err := e.module.translateCourse(ctx, TranslateCourseArgs{CourseID: course.ID}); err != nil {
			t.Errorf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a removed course")
		}
	})
}

func TestTranslatePending(t *testing.T) {
	t.Run("only old text not translated yet is queued", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		author := e.student(t)
		old := e.ukrainianCourse(t, author)
		fresh := e.ukrainianCourse(t, author)
		done := e.ukrainianCourse(t, author)
		file := e.file(t, author, fresh.ID, "Іспит з диференціальних рівнянь")
		comment := e.comment(t, author, fresh.ID, ukrainianComment)
		review := e.review(t, author, e.professor(t), ukrainianReview)

		ids := []string{old.ID.String(), fresh.ID.String(), done.ID.String(), file.ID.String(), comment.ID.String(), review.ID.String()}
		if _, err := e.pool.Exec(ctx, `DELETE FROM jobs WHERE kind LIKE 'study.translate-%' AND (payload->>'courseId' = ANY($1)
			OR payload->>'fileId' = ANY($1) OR payload->>'commentId' = ANY($1) OR payload->>'reviewId' = ANY($1))`, ids); err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			"UPDATE courses SET created_at = '2000-01-01' WHERE id = ANY($1)",
			"UPDATE course_files SET created_at = '2000-01-01' WHERE id = ANY($1)",
			"UPDATE course_comments SET created_at = '2000-01-01' WHERE id = ANY($1)",
			"UPDATE professor_reviews SET created_at = '2000-01-01' WHERE id = ANY($1)",
		} {
			if _, err := e.pool.Exec(ctx, q, []uuid.UUID{old.ID, done.ID, file.ID, comment.ID, review.ID}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.pool.Exec(ctx, "UPDATE courses SET translated_at = NOW() WHERE id = $1", done.ID); err != nil {
			t.Fatal(err)
		}

		if err := e.module.translatePending(ctx, TranslatePendingArgs{}); err != nil {
			t.Fatalf("pending: %v", err)
		}

		cases := []struct {
			name string
			kind string
			key  string
			id   uuid.UUID
			want int
		}{
			{"old course", TranslateCourseArgs{}.Kind(), "courseId", old.ID, 1},
			{"fresh course", TranslateCourseArgs{}.Kind(), "courseId", fresh.ID, 0},
			{"translated course", TranslateCourseArgs{}.Kind(), "courseId", done.ID, 0},
			{"old file", TranslateCourseFileArgs{}.Kind(), "fileId", file.ID, 1},
			{"old comment", TranslateCourseCommentArgs{}.Kind(), "commentId", comment.ID, 1},
			{"old review", TranslateProfessorReviewArgs{}.Kind(), "reviewId", review.ID, 1},
		}
		for _, tc := range cases {
			if n := e.translationJobs(t, tc.kind, tc.key, tc.id); n != tc.want {
				t.Errorf("%s jobs = %d, want %d", tc.name, n, tc.want)
			}
		}
	})
}
