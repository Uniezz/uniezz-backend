package feed

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) speaks(t *testing.T, user testUser, language string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET language = $2 WHERE id = $1", user.id, language); err != nil {
		t.Fatal(err)
	}
}

func (e *testEnv) translatedPost(t *testing.T, author testUser) Post {
	t.Helper()
	post := e.ukrainianPost(t, author)
	if err := e.module.translatePost(context.Background(), TranslatePostArgs{PostID: post.ID}); err != nil {
		t.Fatalf("translate: %v", err)
	}
	return post
}

func (e *testEnv) readPost(t *testing.T, reader testUser, postID uuid.UUID) Post {
	t.Helper()
	return decode[Post](t, e.api.Get("/feed/posts/"+postID.String(), reader.bearer), 200)
}

func TestReadTranslatedPost(t *testing.T) {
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
			post := e.translatedPost(t, e.user(t))
			reader := e.user(t)
			e.speaks(t, reader, tc.language)

			got := e.readPost(t, reader, post.ID)
			if got.Title != tc.prefix+ukrainianTitle || got.Content != tc.prefix+ukrainianContent {
				t.Errorf("got %q / %q", got.Title, got.Content)
			}
		})
	}

	t.Run("the author always gets the original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		e.speaks(t, author, "pl")
		post := e.translatedPost(t, author)

		if got := e.readPost(t, author, post.ID); got.Title != ukrainianTitle || got.Content != ukrainianContent {
			t.Errorf("get: %q / %q", got.Title, got.Content)
		}
		updated := decode[Post](t, e.api.Patch("/feed/posts/"+post.ID.String(), author.bearer, map[string]any{"tags": []string{"dorm"}}), 200)
		if updated.Title != ukrainianTitle {
			t.Errorf("update: %q", updated.Title)
		}
		page := decode[postPage](t, e.api.Get("/feed/posts?authorId="+author.id.String(), author.bearer), 200)
		if len(page.Items) != 1 || page.Items[0].Content != ukrainianContent {
			t.Errorf("list: %+v", page.Items)
		}
	})

	t.Run("a post not translated yet comes as written", func(t *testing.T) {
		e := newTestEnv(t)
		post := e.ukrainianPost(t, e.user(t))
		reader := e.user(t)
		e.speaks(t, reader, "pl")

		if got := e.readPost(t, reader, post.ID); got.Title != ukrainianTitle {
			t.Errorf("got %q", got.Title)
		}
	})

	t.Run("the feed and saved posts are translated", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		post := e.translatedPost(t, author)
		reader := e.user(t)
		e.speaks(t, reader, "en")

		page := decode[postPage](t, e.api.Get("/feed/posts?authorId="+author.id.String(), reader.bearer), 200)
		if len(page.Items) != 1 || page.Items[0].Title != "[en] "+ukrainianTitle {
			t.Errorf("feed: %+v", page.Items)
		}

		if rec := e.api.Put("/feed/posts/"+post.ID.String()+"/save", reader.bearer); rec.Code != 200 {
			t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
		}
		saved := decode[postPage](t, e.api.Get("/feed/posts/saved", reader.bearer), 200)
		if len(saved.Items) != 1 || saved.Items[0].Content != "[en] "+ukrainianContent {
			t.Errorf("saved: %+v", saved.Items)
		}
	})
}

func TestReadTranslatedComment(t *testing.T) {
	ctx := context.Background()

	t.Run("readers get comments and replies in their language and authors the original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.user(t)
		e.speaks(t, author, "pl")
		post := e.createPost(t, author, nil)
		root := e.comment(t, author, post.ID, nil, ukrainianComment)
		reply := e.comment(t, author, post.ID, &root.ID, ukrainianComment)
		for _, id := range []uuid.UUID{root.ID, reply.ID} {
			if err := e.module.translateComment(ctx, TranslateCommentArgs{CommentID: id}); err != nil {
				t.Fatalf("translate: %v", err)
			}
		}
		reader := e.user(t)
		e.speaks(t, reader, "pl")

		roots := decode[commentPage](t, e.api.Get("/feed/posts/"+post.ID.String()+"/comments", reader.bearer), 200)
		if len(roots.Items) != 1 || *roots.Items[0].Content != "[pl] "+ukrainianComment {
			t.Errorf("reader roots: %+v", roots.Items)
		}
		replies := decode[commentPage](t, e.api.Get("/feed/comments/"+root.ID.String()+"/replies", reader.bearer), 200)
		if len(replies.Items) != 1 || *replies.Items[0].Content != "[pl] "+ukrainianComment {
			t.Errorf("reader replies: %+v", replies.Items)
		}

		own := decode[commentPage](t, e.api.Get("/feed/posts/"+post.ID.String()+"/comments", author.bearer), 200)
		if len(own.Items) != 1 || *own.Items[0].Content != ukrainianComment {
			t.Errorf("author roots: %+v", own.Items)
		}
	})
}
