package housing

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestReviewDorm(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a review counts toward the dorm rating and reviewing again replaces it", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		s := e.student(t)
		path := "/housing/dorms/" + dorm.ID.String()

		review := decode[DormReview](t, e.api.Put(path+"/review", s.bearer, map[string]any{"rating": 2, "content": "<i>Loud</i> at night."}), http.StatusOK)
		if review.Rating != 2 || review.Content != "Loud at night." || !review.IsMine || review.DormID != dorm.ID {
			t.Errorf("review = %+v", review)
		}

		again := decode[DormReview](t, e.api.Put(path+"/review", s.bearer, map[string]any{"rating": 4, "content": "Better after the renovation."}), http.StatusOK)
		if again.ID != review.ID || again.Rating != 4 {
			t.Errorf("second review = %+v, want the same id with rating 4", again)
		}

		got := decode[Dorm](t, e.api.Get(path, s.bearer), http.StatusOK)
		if got.RatingCount != 1 || got.RatingAverage != 4 || got.MyRating == nil || *got.MyRating != 4 {
			t.Errorf("dorm rating = %d %v %v", got.RatingCount, got.RatingAverage, got.MyRating)
		}
		guest := decode[Dorm](t, e.api.Get(path), http.StatusOK)
		if guest.MyRating != nil {
			t.Errorf("guest myRating = %v", *guest.MyRating)
		}
	})

	t.Run("a rating outside 1 to 5 or an empty text is refused", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		s := e.student(t)
		path := "/housing/dorms/" + dorm.ID.String() + "/review"
		expectError(t, e.api.Put(path, s.bearer, map[string]any{"rating": 6, "content": "Fine."}), http.StatusBadRequest, "invalid_input")
		expectError(t, e.api.Put(path, s.bearer, map[string]any{"rating": 3, "content": "<p></p>"}), http.StatusBadRequest, "invalid_input")
	})

	t.Run("reviewing an unknown dorm is 404", func(t *testing.T) {
		s := e.student(t)
		rec := e.api.Put("/housing/dorms/"+uuid.NewString()+"/review", s.bearer, map[string]any{"rating": 3, "content": "Fine."})
		expectError(t, rec, http.StatusNotFound, "not_found")
	})

	t.Run("reviewing or deleting a review without a session is 401", func(t *testing.T) {
		path := "/housing/dorms/" + uuid.NewString() + "/review"
		if rec := e.api.Put(path, map[string]any{"rating": 3, "content": "Fine."}); rec.Code != http.StatusUnauthorized {
			t.Errorf("PUT: expected 401, got %d", rec.Code)
		}
		if rec := e.api.Delete(path); rec.Code != http.StatusUnauthorized {
			t.Errorf("DELETE: expected 401, got %d", rec.Code)
		}
	})

	t.Run("a double tap and two students at once keep the counters right", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		a, b := e.student(t), e.student(t)
		path := "/housing/dorms/" + dorm.ID.String() + "/review"

		var wg sync.WaitGroup
		for _, req := range []struct {
			s      student
			rating int
		}{{a, 5}, {a, 5}, {b, 1}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = e.api.Put(path, req.s.bearer, map[string]any{"rating": req.rating, "content": "At once."})
			}()
		}
		wg.Wait()

		var count, sum, rows, rowSum int
		if err := e.pool.QueryRow(context.Background(), "SELECT rating_count, rating_sum FROM dorms WHERE id = $1", dorm.ID).Scan(&count, &sum); err != nil {
			t.Fatalf("read dorm: %v", err)
		}
		if err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*), COALESCE(SUM(rating), 0) FROM dorm_reviews WHERE dorm_id = $1", dorm.ID).Scan(&rows, &rowSum); err != nil {
			t.Fatalf("read reviews: %v", err)
		}
		if count != 2 || sum != 6 || rows != 2 || rowSum != 6 {
			t.Errorf("counters %d/%d, rows %d/%d, want 2/6", count, sum, rows, rowSum)
		}
	})
}

func TestDeleteMyDormReview(t *testing.T) {
	e := newTestEnv(t)

	t.Run("deleting the review removes its rating, and deleting again still succeeds", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		s := e.student(t)
		path := "/housing/dorms/" + dorm.ID.String()
		decode[DormReview](t, e.api.Put(path+"/review", s.bearer, map[string]any{"rating": 3, "content": "Fine."}), http.StatusOK)

		for range 2 {
			if rec := e.api.Delete(path+"/review", s.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
		got := decode[Dorm](t, e.api.Get(path, s.bearer), http.StatusOK)
		if got.RatingCount != 0 || got.RatingAverage != 0 || got.MyRating != nil {
			t.Errorf("dorm rating = %d %v %v", got.RatingCount, got.RatingAverage, got.MyRating)
		}
	})

	t.Run("deleting a review of an unknown dorm succeeds", func(t *testing.T) {
		s := e.student(t)
		if rec := e.api.Delete("/housing/dorms/"+uuid.NewString()+"/review", s.bearer); rec.Code != http.StatusNoContent {
			t.Errorf("expected 204, got %d", rec.Code)
		}
	})
}

func TestListDormReviews(t *testing.T) {
	e := newTestEnv(t)

	t.Run("guests page through reviews newest first", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		path := "/housing/dorms/" + dorm.ID.String()
		var ids []uuid.UUID
		for range 3 {
			s := e.student(t)
			ids = append(ids, decode[DormReview](t, e.api.Put(path+"/review", s.bearer, map[string]any{"rating": 3, "content": "Fine."}), http.StatusOK).ID)
		}

		first := decode[itemPage[DormReview]](t, e.api.Get(path+"/reviews?limit=2"), http.StatusOK)
		if len(first.Items) != 2 || first.Items[0].ID != ids[2] || first.Items[1].ID != ids[1] || first.NextCursor == nil {
			t.Fatalf("first page = %+v", first)
		}
		if first.Items[0].IsMine {
			t.Error("a guest sees isMine true")
		}
		second := decode[itemPage[DormReview]](t, e.api.Get(path+"/reviews?limit=2&cursor="+*first.NextCursor), http.StatusOK)
		if len(second.Items) != 1 || second.Items[0].ID != ids[0] || second.NextCursor != nil {
			t.Fatalf("second page = %+v", second)
		}
	})

	t.Run("reviews of students blocked either way are left out", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		path := "/housing/dorms/" + dorm.ID.String()
		viewer, blocked, blocker, other := e.student(t), e.student(t), e.student(t), e.student(t)
		e.block(t, viewer.id, blocked.id)
		e.block(t, blocker.id, viewer.id)
		for _, s := range []student{blocked, blocker, other} {
			decode[DormReview](t, e.api.Put(path+"/review", s.bearer, map[string]any{"rating": 3, "content": "Fine."}), http.StatusOK)
		}

		page := decode[itemPage[DormReview]](t, e.api.Get(path+"/reviews", viewer.bearer), http.StatusOK)
		if len(page.Items) != 1 {
			t.Fatalf("viewer sees %d reviews, want only the unblocked one", len(page.Items))
		}
	})

	t.Run("the reviews of an unknown dorm are 404", func(t *testing.T) {
		expectError(t, e.api.Get("/housing/dorms/"+uuid.NewString()+"/reviews"), http.StatusNotFound, "not_found")
	})
}
