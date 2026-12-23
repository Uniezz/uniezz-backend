package feed

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type postLikePage struct {
	Items      []PostLike `json:"items"`
	NextCursor *string    `json:"nextCursor"`
}

func (e *testEnv) likers(t *testing.T, path string, viewer testUser) []uuid.UUID {
	t.Helper()
	page := decode[postLikePage](t, e.api.Get(path, viewer.bearer), http.StatusOK)
	ids := make([]uuid.UUID, 0, len(page.Items))
	for _, item := range page.Items {
		ids = append(ids, item.Student.ID)
	}
	return ids
}

func TestListPostLikes(t *testing.T) {
	e := newTestEnv(t)

	t.Run("pages through the likers, latest first", func(t *testing.T) {
		post := e.createPost(t, e.user(t), nil)
		path := "/feed/posts/" + post.ID.String()
		viewer := e.user(t)
		first, second, third := e.user(t), e.user(t), e.user(t)
		for _, liker := range []testUser{first, second, third} {
			expectStatus(t, e.api.Put(path+"/like", liker.bearer), http.StatusOK)
		}

		page := decode[postLikePage](t, e.api.Get(path+"/likes?limit=2", viewer.bearer), http.StatusOK)
		if len(page.Items) != 2 || page.Items[0].Student.ID != third.id || page.Items[1].Student.ID != second.id || page.NextCursor == nil {
			t.Fatalf("first page = %+v", page)
		}
		if name := page.Items[0].Student.FirstName; name == nil || *name != "Jan" || page.Items[0].LikedAt.IsZero() {
			t.Errorf("like = %+v", page.Items[0])
		}
		page = decode[postLikePage](t, e.api.Get(path+"/likes?limit=2&cursor="+*page.NextCursor, viewer.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].Student.ID != first.id || page.NextCursor != nil {
			t.Errorf("last page = %+v", page)
		}
	})

	t.Run("likes made at the same moment are neither skipped nor repeated", func(t *testing.T) {
		post := e.createPost(t, e.user(t), nil)
		path := "/feed/posts/" + post.ID.String()
		viewer := e.user(t)
		for range 3 {
			expectStatus(t, e.api.Put(path+"/like", e.user(t).bearer), http.StatusOK)
		}
		if _, err := e.pool.Exec(context.Background(), "UPDATE feed_post_likes SET created_at = NOW() WHERE post_id = $1", post.ID); err != nil {
			t.Fatal(err)
		}

		seen := map[uuid.UUID]bool{}
		cursor := ""
		for range 3 {
			page := decode[postLikePage](t, e.api.Get(path+"/likes?limit=1"+cursor, viewer.bearer), http.StatusOK)
			for _, item := range page.Items {
				seen[item.Student.ID] = true
			}
			if page.NextCursor != nil {
				cursor = "&cursor=" + *page.NextCursor
			}
		}
		if len(seen) != 3 {
			t.Errorf("saw %d distinct likers, want 3", len(seen))
		}
	})

	t.Run("a post without likes has an empty list", func(t *testing.T) {
		author := e.user(t)
		post := e.createPost(t, author, nil)

		page := decode[postLikePage](t, e.api.Get("/feed/posts/"+post.ID.String()+"/likes", author.bearer), http.StatusOK)
		if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
			t.Errorf("page = %+v", page)
		}
	})

	t.Run("blocked and banned likers are left out", func(t *testing.T) {
		post := e.createPost(t, e.user(t), nil)
		path := "/feed/posts/" + post.ID.String()
		viewer, blocked, blocker, banned, visible := e.user(t), e.user(t), e.user(t), e.user(t), e.user(t)
		for _, liker := range []testUser{blocked, blocker, banned, visible} {
			expectStatus(t, e.api.Put(path+"/like", liker.bearer), http.StatusOK)
		}
		e.block(t, viewer, blocked)
		e.block(t, blocker, viewer)
		if _, err := e.pool.Exec(context.Background(), "UPDATE users SET banned_at = NOW() WHERE id = $1", banned.id); err != nil {
			t.Fatal(err)
		}

		if ids := e.likers(t, path+"/likes", viewer); len(ids) != 1 || ids[0] != visible.id {
			t.Errorf("likers = %v, want only %s", ids, visible.id)
		}
	})

	t.Run("an unverified student gets 403", func(t *testing.T) {
		post := e.createPost(t, e.user(t), nil)
		viewer := e.user(t)
		if _, err := e.pool.Exec(context.Background(), "UPDATE users SET verified_at = NULL, verified_by = NULL WHERE id = $1", viewer.id); err != nil {
			t.Fatal(err)
		}

		expectError(t, e.api.Get("/feed/posts/"+post.ID.String()+"/likes", viewer.bearer), http.StatusForbidden, "not_verified")
	})

	t.Run("a missing post or one by a blocked author is not found", func(t *testing.T) {
		author, viewer := e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		e.block(t, author, viewer)

		expectError(t, e.api.Get("/feed/posts/"+post.ID.String()+"/likes", viewer.bearer), http.StatusNotFound, "not_found")
		expectError(t, e.api.Get("/feed/posts/"+uuid.NewString()+"/likes", viewer.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("a broken cursor is rejected", func(t *testing.T) {
		author := e.user(t)
		post := e.createPost(t, author, nil)

		expectError(t, e.api.Get("/feed/posts/"+post.ID.String()+"/likes?cursor=!", author.bearer), http.StatusBadRequest, "invalid_cursor")
	})

	t.Run("without a session returns 401", func(t *testing.T) {
		expectStatus(t, e.api.Get("/feed/posts/"+uuid.NewString()+"/likes"), http.StatusUnauthorized)
	})
}
