package housing

import (
	"context"
	"net/http"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/rewards"
)

func TestReviewReward(t *testing.T) {
	e := newTestEnv(t)

	t.Run("the first review of a dorm pays once, not again for an edit or a review written again", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		author := e.student(t)
		path := "/housing/dorms/" + dorm.ID.String() + "/review"

		e.review(t, author, dorm.ID, "Cicho i czysto.")
		e.review(t, author, dorm.ID, "Cicho, czysto, kuchnia mała.")
		if rec := e.api.Delete(path, author.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
		}
		e.review(t, author, dorm.ID, "Jednak polecam.")

		var coins int
		if err := e.pool.QueryRow(context.Background(),
			"SELECT COALESCE(SUM(amount), 0)::int FROM coin_grants WHERE user_id = $1 AND reason = $2", author.id, rewards.ReasonDormReviewed).Scan(&coins); err != nil {
			t.Fatal(err)
		}
		if coins != 15 {
			t.Errorf("coins = %d, want 15", coins)
		}
	})
}
