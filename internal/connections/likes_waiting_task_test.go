package connections

import (
	"context"
	"net/http"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
)

func TestLikesWaiting(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	liker, liked, matched := e.user(t), e.user(t), e.user(t)
	for _, u := range []testUser{liker, liked, matched} {
		e.openTo(t, u, ModeFriends)
	}
	like := func(from, to testUser) {
		t.Helper()
		for _, c := range e.discover(t, from, "mode=friends&limit=20") {
			if c.Student.ID == to.id {
				decode[ActionResult](t, e.act(from, c.CandidateID, ModeFriends, "like"), http.StatusOK)
				return
			}
		}
		t.Fatal("no card for the student to like")
	}
	like(liker, liked)
	like(liker, matched)
	like(matched, liker)

	if err := e.module.sendLikesWaiting(ctx); err != nil {
		t.Fatal(err)
	}
	counts := map[testUser]int{}
	for _, n := range e.push.notices() {
		if n.Event != push.EventLikesWaiting {
			continue
		}
		for _, u := range []testUser{liker, liked, matched} {
			if n.RecipientIDs[0] == u.id {
				counts[u] = n.Count
			}
		}
	}
	if counts[liked] != 1 || len(counts) != 1 {
		t.Errorf("likes waiting = %v, want only the liked student with 1", counts)
	}
}
