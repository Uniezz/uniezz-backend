package connections

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
)

const testSuperLikePrice = 50

func (e *testEnv) superLike(u, target testUser, t *testing.T, price int) *httptest.ResponseRecorder {
	t.Helper()
	var candidate string
	for _, c := range e.discover(t, u, "mode=friends&limit=20") {
		if c.Student.ID == target.id {
			candidate = c.CandidateID.String()
		}
	}
	return e.api.Put("/connections/candidates/"+candidate, u.bearer, map[string]any{"mode": "friends", "action": "superLike", "price": price})
}

func (e *testEnv) coins(t *testing.T, u testUser) int {
	t.Helper()
	var coins int
	if err := e.pool.QueryRow(context.Background(), "SELECT COALESCE((SELECT coins FROM coin_balances WHERE user_id = $1), 0)", u.id).Scan(&coins); err != nil {
		t.Fatal(err)
	}
	return coins
}

func TestSuperLike(t *testing.T) {
	e := newTestEnv(t)
	liker := e.user(t)
	e.openTo(t, liker, ModeFriends)
	targets := make([]testUser, 4)
	for i := range targets {
		targets[i] = e.user(t)
		e.openTo(t, targets[i], ModeFriends)
	}

	expectError(t, e.superLike(liker, targets[0], t, testSuperLikePrice), http.StatusConflict, "not_enough_coins")
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO coin_balances (user_id, coins) VALUES ($1, 1000)
		ON CONFLICT (user_id) DO UPDATE SET coins = 1000`, liker.id); err != nil {
		t.Fatal(err)
	}
	expectError(t, e.superLike(liker, targets[0], t, 1), http.StatusConflict, "price_changed")
	for _, target := range targets[:3] {
		if got := decode[ActionResult](t, e.superLike(liker, target, t, testSuperLikePrice), http.StatusOK); got.Matched {
			t.Error("matched without a like back")
		}
	}
	expectError(t, e.superLike(liker, targets[3], t, testSuperLikePrice), http.StatusTooManyRequests, "super_like_limit")
	if got := e.coins(t, liker); got != 1000-3*testSuperLikePrice {
		t.Errorf("coins = %d", got)
	}
	left := decode[struct{ LikesRemaining, SuperLikesRemaining int }](t, e.api.Get("/connections/discover?mode=friends", liker.bearer), http.StatusOK)
	if left.LikesRemaining != likeLimit-3 || left.SuperLikesRemaining != 0 {
		t.Errorf("left = %+v", left)
	}

	first := e.discover(t, targets[0], "mode=friends")[0]
	if first.Student.ID != liker.id || !first.SuperLiked {
		t.Fatalf("first card = %+v", first)
	}
	notices := 0
	for _, n := range e.push.notices() {
		if n.Event == push.EventSuperLike && n.ActorID == liker.id && n.Mode == string(ModeFriends) {
			notices++
		}
	}
	if notices != 3 {
		t.Errorf("super like notices = %d, want 3", notices)
	}
	if got := decode[ActionResult](t, e.act(targets[0], first.CandidateID, ModeFriends, "like"), http.StatusOK); !got.Matched {
		t.Error("a like back did not match")
	}
}
