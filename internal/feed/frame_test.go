package feed

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) giveCoins(t *testing.T, u testUser, coins int) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `
		INSERT INTO coin_balances (user_id, coins) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET coins = coin_balances.coins + EXCLUDED.coins`, u.id, coins); err != nil {
		t.Fatalf("give coins: %v", err)
	}
}

func TestPostFrame(t *testing.T) {
	e := newTestEnv(t)
	framed := func(price int) map[string]any {
		return postBody(map[string]any{"frame": map[string]any{"hue": 340, "price": price}})
	}

	t.Run("a frame is charged once for a post and its retry", func(t *testing.T) {
		u := e.user(t)
		e.giveCoins(t, u, 120)
		key := "Idempotency-Key: " + uuid.NewString()
		for range 2 {
			post := decode[Post](t, e.api.Post("/feed/posts", u.bearer, key, framed(50)), http.StatusCreated)
			if post.FrameHue == nil || *post.FrameHue != 340 {
				t.Errorf("frameHue = %v, want 340", post.FrameHue)
			}
		}
		if got := e.coins(t, u); got != 70 {
			t.Errorf("coins = %d, want 70", got)
		}
	})

	t.Run("a post whose frame cannot be paid is not created", func(t *testing.T) {
		u := e.user(t)
		e.giveCoins(t, u, 49)
		expectError(t, e.api.Post("/feed/posts", u.bearer, framed(50)), http.StatusConflict, "not_enough_coins")
		expectError(t, e.api.Post("/feed/posts", u.bearer, framed(1)), http.StatusConflict, "price_changed")
		var posts int
		if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM feed_posts WHERE author_id = $1", u.id).Scan(&posts); err != nil {
			t.Fatal(err)
		}
		if posts != 0 || e.coins(t, u) != 49 {
			t.Errorf("posts %d, coins %d; want 0, 49", posts, e.coins(t, u))
		}
	})

	t.Run("posts and comments carry what their author wears", func(t *testing.T) {
		u := e.user(t)
		if _, err := e.pool.Exec(context.Background(), "INSERT INTO worn_styles (user_id, name_hue, badge, frame) VALUES ($1, 12, '🐸', 'cat_ears')", u.id); err != nil {
			t.Fatal(err)
		}
		post := e.createPost(t, u, nil)
		comment := decode[Comment](t, e.api.Post("/feed/posts/"+post.ID.String()+"/comments", u.bearer, map[string]any{"content": "Hej wszystkim"}), http.StatusCreated)
		for _, author := range []*Author{&post.Author, comment.Author} {
			if s := author.Style; s.NameHue == nil || *s.NameHue != 12 || s.Badge == nil || *s.Badge != "🐸" || s.Frame == nil || *s.Frame != "cat_ears" {
				t.Errorf("style = %+v", s)
			}
		}
		if post.FrameHue != nil {
			t.Errorf("frameHue = %v, want none", *post.FrameHue)
		}
	})
}
