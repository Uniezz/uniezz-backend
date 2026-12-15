package housing

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestTranslatePending(t *testing.T) {
	t.Run("only old reviews not translated yet are queued", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		staff := e.moderator(t)
		old := e.review(t, e.student(t), e.dorm(t, staff, nil).ID, ukrainianReview)
		fresh := e.review(t, e.student(t), e.dorm(t, staff, nil).ID, ukrainianReview)
		done := e.review(t, e.student(t), e.dorm(t, staff, nil).ID, ukrainianReview)
		if _, err := e.pool.Exec(ctx, "DELETE FROM jobs WHERE payload->>'reviewId' = ANY($1)", []string{old.ID.String(), fresh.ID.String(), done.ID.String()}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE dorm_reviews SET created_at = '2000-01-01' WHERE id = ANY($1)", []uuid.UUID{old.ID, done.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE dorm_reviews SET translated_at = NOW() WHERE id = $1", done.ID); err != nil {
			t.Fatal(err)
		}

		if err := e.module.translatePending(ctx, TranslatePendingArgs{}); err != nil {
			t.Fatalf("pending: %v", err)
		}

		if n := e.translationJobs(t, old.ID); n != 1 {
			t.Errorf("old review jobs = %d, want 1", n)
		}
		if n := e.translationJobs(t, fresh.ID); n != 0 {
			t.Errorf("fresh review jobs = %d, want 0", n)
		}
		if n := e.translationJobs(t, done.ID); n != 0 {
			t.Errorf("translated review jobs = %d, want 0", n)
		}
	})
}
