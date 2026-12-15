package study

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

const ukrainianComment = "Дякую, викладач пояснює все дуже зрозуміло і цікаво"

func (e *testEnv) comment(t *testing.T, author student, courseID uuid.UUID, content string) CourseComment {
	t.Helper()
	return decode[CourseComment](t, e.api.Post("/study/courses/"+courseID.String()+"/comments", author.bearer, map[string]any{"content": content}), http.StatusCreated)
}

func (e *testEnv) commentTranslations(t *testing.T, commentID uuid.UUID) map[string]string {
	t.Helper()
	return e.textTranslations(t, "SELECT language, content FROM course_comment_translations WHERE comment_id = $1", commentID)
}

func TestTranslateCourseComment(t *testing.T) {
	ctx := context.Background()

	t.Run("a comment is queued and translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		c := e.comment(t, author, e.course(t, author, nil).ID, ukrainianComment)

		if n := e.translationJobs(t, TranslateCourseCommentArgs{}.Kind(), "commentId", c.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
		if err := e.module.translateCourseComment(ctx, TranslateCourseCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		got := e.commentTranslations(t, c.ID)
		if len(got) != 3 || got["ru"] != "[ru] "+ukrainianComment {
			t.Errorf("translations = %v", got)
		}
		if _, ok := got["uk"]; ok {
			t.Error("the source language was translated")
		}
	})

	t.Run("a comment without words is marked done without google", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		c := e.comment(t, author, e.course(t, author, nil).ID, "👍👍")

		if err := e.module.translateCourseComment(ctx, TranslateCourseCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a comment without words")
		}
		if lang, translated := e.sourceLanguage(t, "course_comments", c.ID); lang != nil || !translated {
			t.Errorf("language = %v, translated = %v", lang, translated)
		}
	})

	t.Run("a removed comment loses its translations and is not translated again", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		c := e.comment(t, author, e.course(t, author, nil).ID, ukrainianComment)
		if err := e.module.translateCourseComment(ctx, TranslateCourseCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		if _, err := e.module.RemoveContent(ctx, "course_comment", c.ID); err != nil {
			t.Fatalf("remove: %v", err)
		}

		if got := e.commentTranslations(t, c.ID); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		e.words.calls = nil
		if err := e.module.translateCourseComment(ctx, TranslateCourseCommentArgs{CommentID: c.ID}); err != nil {
			t.Errorf("translating a removed comment: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a removed comment")
		}
	})
}
