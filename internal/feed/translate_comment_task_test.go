package feed

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

const ukrainianComment = "Дякую, я теж шукаю кімнату біля університету"

func (e *testEnv) commentTranslations(t *testing.T, commentID uuid.UUID) map[string]string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT language, content FROM feed_comment_translations WHERE comment_id = $1", commentID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var lang, content string
		if err := rows.Scan(&lang, &content); err != nil {
			t.Fatal(err)
		}
		out[lang] = content
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTranslateComment(t *testing.T) {
	ctx := context.Background()

	t.Run("a comment is queued and translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.createPost(t, author, nil)
		c := e.comment(t, author, post.ID, nil, ukrainianComment)

		if n := e.translationJobs(t, TranslateCommentArgs{}.Kind(), "commentId", c.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
		if err := e.module.translateComment(ctx, TranslateCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		got := e.commentTranslations(t, c.ID)
		if len(got) != 3 || got["en"] != "[en] "+ukrainianComment {
			t.Errorf("translations = %v", got)
		}
		if _, ok := got["uk"]; ok {
			t.Error("the source language was translated")
		}
	})

	t.Run("a comment without words is marked done without google", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.createPost(t, author, nil)
		c := e.comment(t, author, post.ID, nil, "👍👍")

		if err := e.module.translateComment(ctx, TranslateCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a comment without words")
		}
		var lang *string
		var translated bool
		err := e.pool.QueryRow(ctx, "SELECT language, translated_at IS NOT NULL FROM feed_comments WHERE id = $1", c.ID).Scan(&lang, &translated)
		if err != nil {
			t.Fatal(err)
		}
		if lang != nil || !translated {
			t.Errorf("language = %v, translated = %v", lang, translated)
		}
	})

	t.Run("editing a comment drops its translations and queues a new one", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.createPost(t, author, nil)
		c := e.comment(t, author, post.ID, nil, ukrainianComment)
		if err := e.module.translateComment(ctx, TranslateCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		decode[Comment](t, e.api.Patch("/feed/comments/"+c.ID.String(), author.bearer, map[string]any{"content": "Вже знайшов, дякую всім"}), 200)

		if got := e.commentTranslations(t, c.ID); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if n := e.translationJobs(t, TranslateCommentArgs{}.Kind(), "commentId", c.ID); n != 2 {
			t.Errorf("jobs = %d, want 2", n)
		}
	})

	t.Run("sending the same comment text again keeps translations", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.createPost(t, author, nil)
		c := e.comment(t, author, post.ID, nil, ukrainianComment)
		if err := e.module.translateComment(ctx, TranslateCommentArgs{CommentID: c.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		decode[Comment](t, e.api.Patch("/feed/comments/"+c.ID.String(), author.bearer, map[string]any{"content": ukrainianComment}), 200)

		if got := e.commentTranslations(t, c.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("a deleted comment with replies loses its translations", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.createPost(t, author, nil)
		root := e.comment(t, author, post.ID, nil, ukrainianComment)
		e.comment(t, author, post.ID, &root.ID, "Відповідь на коментар")
		if err := e.module.translateComment(ctx, TranslateCommentArgs{CommentID: root.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		rec := e.api.Delete("/feed/comments/"+root.ID.String(), author.bearer)
		if rec.Code != 204 {
			t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
		}

		if got := e.commentTranslations(t, root.ID); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if err := e.module.translateComment(ctx, TranslateCommentArgs{CommentID: root.ID}); err != nil {
			t.Errorf("translating a deleted comment: %v", err)
		}
		if got := e.commentTranslations(t, root.ID); len(got) != 0 {
			t.Errorf("a deleted comment was translated again: %v", got)
		}
	})
}
