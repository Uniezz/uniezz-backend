package connections

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestBlockStudent(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)

	expectError(t, e.api.Put("/connections/blocks/"+uuid.NewString(), a.bearer), http.StatusNotFound, "not_found")
	expectError(t, e.api.Put(e.blockPath(a), a.bearer), http.StatusBadRequest, "invalid_input")

	for range 2 {
		if rec := e.api.Put(e.blockPath(b), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("block: %d %s", rec.Code, rec.Body.String())
		}
	}
	if cards := e.discover(t, b, "mode=friends"); len(cards) != 0 {
		t.Errorf("blocker shown to the blocked student: %+v", cards)
	}
	expectError(t, e.api.Get("/profiles/"+a.id.String(), b.bearer), http.StatusNotFound, "not_found")

	if rec := e.api.Put(e.blockPath(a), b.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("reverse block: %d %s", rec.Code, rec.Body.String())
	}
	for range 2 {
		if rec := e.api.Delete(e.blockPath(b), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("unblock: %d %s", rec.Code, rec.Body.String())
		}
	}
	if cards := e.discover(t, b, "mode=friends"); len(cards) != 0 {
		t.Errorf("student visible while the reverse block remains: %+v", cards)
	}
	if rec := e.api.Delete(e.blockPath(a), b.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("remove reverse block: %d %s", rec.Code, rec.Body.String())
	}
	if cards := e.discover(t, b, "mode=friends"); len(cards) != 1 {
		t.Errorf("unblocked student not shown: %+v", cards)
	}
}

func TestBlockStaff(t *testing.T) {
	e := newTestEnv(t)
	student, moderator := e.user(t), e.user(t)
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO user_roles (user_id, role) VALUES ($1, 'moderator')", moderator.id); err != nil {
		t.Fatal(err)
	}

	expectError(t, e.api.Put(e.blockPath(moderator), student.bearer), http.StatusConflict, "target_is_staff")
	var blocks int
	if err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*)::int FROM blocks WHERE blocker_id = $1", student.id).Scan(&blocks); err != nil {
		t.Fatal(err)
	}
	if blocks != 0 {
		t.Errorf("blocks = %d, want 0", blocks)
	}
	if rec := e.api.Put(e.blockPath(student), moderator.bearer); rec.Code != http.StatusNoContent {
		t.Errorf("staff blocking a student: %d %s", rec.Code, rec.Body.String())
	}
}

func TestListBlockedStudents(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	c := e.user(t)

	expectError(t, e.api.Get("/connections/blocks"), http.StatusUnauthorized, "unauthorized")

	type blockedPage struct {
		Items      []BlockedStudent `json:"items"`
		NextCursor *string          `json:"nextCursor"`
	}

	for _, blocked := range []testUser{b, c} {
		if rec := e.api.Put(e.blockPath(blocked), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("block: %d %s", rec.Code, rec.Body.String())
		}
	}

	first := decode[blockedPage](t, e.api.Get("/connections/blocks?limit=1", a.bearer), http.StatusOK)
	if len(first.Items) != 1 {
		t.Fatalf("first page has %d items, want 1", len(first.Items))
	}
	if first.Items[0].ID != b.id && first.Items[0].ID != c.id {
		t.Errorf("first page id = %s, want b or c", first.Items[0].ID)
	}
	if first.Items[0].BlockedAt.IsZero() {
		t.Error("blockedAt is zero")
	}
	if first.Items[0].FirstName == nil || *first.Items[0].FirstName != "Jan" ||
		first.Items[0].LastName == nil || *first.Items[0].LastName != "Kowalski" ||
		first.Items[0].UniversityID != "umcs" {
		t.Errorf("blocked profile = %+v, want the user's name and university", first.Items[0])
	}
	if first.NextCursor == nil {
		t.Fatal("first page nextCursor is null")
	}

	second := decode[blockedPage](t, e.api.Get("/connections/blocks?limit=1&cursor="+*first.NextCursor, a.bearer), http.StatusOK)
	if len(second.Items) != 1 {
		t.Fatalf("second page has %d items, want 1", len(second.Items))
	}
	if second.NextCursor != nil {
		t.Errorf("second page nextCursor = %q, want null", *second.NextCursor)
	}
	ids := map[uuid.UUID]bool{first.Items[0].ID: true, second.Items[0].ID: true}
	if !ids[b.id] || !ids[c.id] {
		t.Errorf("blocked pages = %v, want b and c", ids)
	}

	if rec := e.api.Delete("/connections/blocks/"+uuid.NewString(), a.bearer); rec.Code != http.StatusNoContent {
		t.Errorf("unblock unknown student: %d %s", rec.Code, rec.Body.String())
	}
}

func TestBlockRemovesFollowsAndPreventsNewOnes(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)

	followPath := "/profiles/" + b.id.String() + "/follow"
	if rec := e.api.Put(followPath, a.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("follow before block: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.api.Put("/profiles/"+a.id.String()+"/follow", b.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("reverse follow before block: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.api.Put(e.blockPath(b), a.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("block: %d %s", rec.Code, rec.Body.String())
	}

	var count int
	if err := e.pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM profile_follows WHERE (follower_id = $1 AND followed_id = $2) OR (follower_id = $2 AND followed_id = $1)",
		a.id, b.id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("blocked pair has %d follows, want none", count)
	}

	for _, caller := range []testUser{a, b} {
		targetID := b.id
		if caller.id == b.id {
			targetID = a.id
		}
		rec := e.api.Put("/profiles/"+targetID.String()+"/follow", caller.bearer)
		if rec.Code != http.StatusNotFound {
			t.Errorf("follow blocked profile: expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	}
}

func TestBlockRacingFollowLeavesNoFollow(t *testing.T) {
	e := newTestEnv(t)

	for range 10 {
		a := e.user(t)
		b := e.user(t)

		var wg sync.WaitGroup
		var follow, block *httptest.ResponseRecorder
		wg.Go(func() { follow = e.api.Put("/profiles/"+b.id.String()+"/follow", a.bearer) })
		wg.Go(func() { block = e.api.Put(e.blockPath(a), b.bearer) })
		wg.Wait()

		if follow.Code != http.StatusNoContent && follow.Code != http.StatusNotFound {
			t.Errorf("follow: expected 204 or 404, got %d: %s", follow.Code, follow.Body.String())
		}
		if block.Code != http.StatusNoContent {
			t.Fatalf("block: expected 204, got %d: %s", block.Code, block.Body.String())
		}

		var rows, followers, following int
		err := e.pool.QueryRow(t.Context(), `
			SELECT
				(SELECT COUNT(*) FROM profile_follows WHERE follower_id = $1 AND followed_id = $2),
				(SELECT COALESCE(MAX(followers_count), 0) FROM profile_follow_counts WHERE user_id = $2),
				(SELECT COALESCE(MAX(following_count), 0) FROM profile_follow_counts WHERE user_id = $1)`,
			a.id, b.id).Scan(&rows, &followers, &following)
		if err != nil {
			t.Fatal(err)
		}
		if rows != 0 || followers != 0 || following != 0 {
			t.Errorf("after the block: %d follow rows, followers_count %d, following_count %d, want all 0", rows, followers, following)
		}
	}
}
