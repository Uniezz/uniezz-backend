package feed

import (
	"context"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

const ukrainianTitle = "Шукаю сусіда в гуртожиток"
const ukrainianContent = "Хто знає, де купити квиток на автобус до університету?"

func (e *testEnv) postTranslations(t *testing.T, postID uuid.UUID) map[string]postText {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT language, title, content FROM feed_post_translations WHERE post_id = $1", postID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]postText{}
	for rows.Next() {
		var lang string
		var tr postText
		if err := rows.Scan(&lang, &tr.Title, &tr.Content); err != nil {
			t.Fatal(err)
		}
		out[lang] = tr
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *testEnv) postLanguage(t *testing.T, postID uuid.UUID) (*string, bool) {
	t.Helper()
	var lang *string
	var translated bool
	err := e.pool.QueryRow(context.Background(), "SELECT language, translated_at IS NOT NULL FROM feed_posts WHERE id = $1", postID).Scan(&lang, &translated)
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

func (e *testEnv) ukrainianPost(t *testing.T, author testUser) Post {
	t.Helper()
	return e.createPost(t, author, map[string]any{"title": ukrainianTitle, "content": ukrainianContent})
}

func TestTranslatePost(t *testing.T) {
	ctx := context.Background()

	t.Run("creating a post queues its translation", func(t *testing.T) {
		e := newTestEnv(t)
		post := e.ukrainianPost(t, e.user(t))

		if n := e.translationJobs(t, TranslatePostArgs{}.Kind(), "postId", post.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("a post is translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		post := e.ukrainianPost(t, e.user(t))

		if err := e.module.translatePost(ctx, TranslatePostArgs{PostID: post.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		got := e.postTranslations(t, post.ID)
		if len(got) != 3 {
			t.Fatalf("translations = %v, want pl, en, ru", got)
		}
		if got["pl"].Title != "[pl] "+ukrainianTitle || got["pl"].Content != "[pl] "+ukrainianContent {
			t.Errorf("pl = %+v", got["pl"])
		}
		if _, ok := got["uk"]; ok {
			t.Error("the source language was translated")
		}
		lang, translated := e.postLanguage(t, post.ID)
		if lang == nil || *lang != "uk" || !translated {
			t.Errorf("language = %v, translated = %v", lang, translated)
		}
		for _, c := range e.words.calls {
			if c.Source != "uk" {
				t.Errorf("sent source %q, want uk", c.Source)
			}
		}
	})

	t.Run("a retry does not pay again for languages already stored", func(t *testing.T) {
		e := newTestEnv(t)
		post := e.ukrainianPost(t, e.user(t))

		e.words.failOn = translate.English
		if err := e.module.translatePost(ctx, TranslatePostArgs{PostID: post.ID}); err == nil {
			t.Fatal("translate: want an error while google is down")
		}
		if _, translated := e.postLanguage(t, post.ID); translated {
			t.Error("a failed post was marked translated")
		}

		e.words.failOn = ""
		e.words.calls = nil
		if err := e.module.translatePost(ctx, TranslatePostArgs{PostID: post.ID}); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := e.words.targets(); slices.Contains(got, translate.Polish) {
			t.Errorf("retry translated %v, pl was already stored", got)
		}
		if got := e.postTranslations(t, post.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("google detects the language when the detector is unsure", func(t *testing.T) {
		e := newTestEnv(t)
		post := e.createPost(t, e.user(t), map[string]any{"title": "Wohnung frei", "content": "Ab nächsten Monat, Nähe Campus, ruhig."})
		e.words.detected = "de"

		if err := e.module.translatePost(ctx, TranslatePostArgs{PostID: post.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		lang, _ := e.postLanguage(t, post.ID)
		if lang == nil {
			t.Fatal("language = nil, want a detected language")
		}
		if got := e.postTranslations(t, post.ID); len(got) < 3 {
			t.Errorf("translations = %v", got)
		}
	})

	t.Run("a translation of old text is not stored after an edit", func(t *testing.T) {
		e := newTestEnv(t)
		post := e.ukrainianPost(t, e.user(t))

		stored, err := e.module.translations.savePost(ctx, post.ID, postText{Title: "old", Content: "old text"}, "pl", postText{Title: "x", Content: "y"})
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		if stored || len(e.postTranslations(t, post.ID)) != 0 {
			t.Error("a translation of text the post no longer has was stored")
		}
	})

	t.Run("editing the text drops translations and queues a new one", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.ukrainianPost(t, author)
		if err := e.module.translatePost(ctx, TranslatePostArgs{PostID: post.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		decode[Post](t, e.api.Patch("/feed/posts/"+post.ID.String(), author.bearer, map[string]any{"content": "Новий текст оголошення про гуртожиток."}), 200)

		if got := e.postTranslations(t, post.ID); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if _, translated := e.postLanguage(t, post.ID); translated {
			t.Error("an edited post is still marked translated")
		}
		if n := e.translationJobs(t, TranslatePostArgs{}.Kind(), "postId", post.ID); n != 2 {
			t.Errorf("jobs = %d, want 2", n)
		}
	})

	t.Run("editing only tags keeps translations", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.ukrainianPost(t, author)
		if err := e.module.translatePost(ctx, TranslatePostArgs{PostID: post.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		decode[Post](t, e.api.Patch("/feed/posts/"+post.ID.String(), author.bearer, map[string]any{"tags": []string{"dorm"}, "title": ukrainianTitle}), 200)

		if got := e.postTranslations(t, post.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("a deleted post needs no translation", func(t *testing.T) {
		e := newTestEnv(t)
		if err := e.module.translatePost(ctx, TranslatePostArgs{PostID: uuid.New()}); err != nil {
			t.Errorf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a missing post")
		}
	})
}

func TestTranslatePending(t *testing.T) {
	t.Run("only old posts not translated yet are queued", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		author := e.user(t)
		old := e.ukrainianPost(t, author)
		fresh := e.ukrainianPost(t, author)
		done := e.ukrainianPost(t, author)
		if _, err := e.pool.Exec(ctx, "DELETE FROM jobs WHERE payload->>'postId' = ANY($1)", []string{old.ID.String(), fresh.ID.String(), done.ID.String()}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE feed_posts SET created_at = '2000-01-01' WHERE id = ANY($1)", []uuid.UUID{old.ID, done.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE feed_posts SET translated_at = NOW() WHERE id = $1", done.ID); err != nil {
			t.Fatal(err)
		}

		if err := e.module.translatePending(ctx, TranslatePendingArgs{}); err != nil {
			t.Fatalf("pending: %v", err)
		}

		kind := TranslatePostArgs{}.Kind()
		if n := e.translationJobs(t, kind, "postId", old.ID); n != 1 {
			t.Errorf("old post jobs = %d, want 1", n)
		}
		if n := e.translationJobs(t, kind, "postId", fresh.ID); n != 0 {
			t.Errorf("fresh post jobs = %d, want 0", n)
		}
		if n := e.translationJobs(t, kind, "postId", done.ID); n != 0 {
			t.Errorf("translated post jobs = %d, want 0", n)
		}
	})
}
