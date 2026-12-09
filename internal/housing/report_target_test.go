package housing

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestReportTarget(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a dorm review reports its author and a copy of the text", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		s := e.student(t)
		review := decode[DormReview](t, e.api.Put("/housing/dorms/"+dorm.ID.String()+"/review", s.bearer, map[string]any{"rating": 1, "content": "Rude staff."}), http.StatusOK)

		author, snapshot, err := e.module.ReportTarget(ctx, uuid.New(), reportTargetDormReview, review.ID)
		if err != nil {
			t.Fatalf("ReportTarget: %v", err)
		}
		if author != s.id || snapshot["content"] != "Rude staff." || snapshot["rating"] != 1 || snapshot["dormId"] != dorm.ID {
			t.Errorf("author %s, snapshot %v", author, snapshot)
		}
	})

	t.Run("an unknown review or another target type is not found", func(t *testing.T) {
		if _, _, err := e.module.ReportTarget(ctx, uuid.New(), reportTargetDormReview, uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("unknown review: err = %v", err)
		}
		if _, _, err := e.module.ReportTarget(ctx, uuid.New(), "post", uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("other type: err = %v", err)
		}
	})
}

func TestRemoveContent(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("removing a review takes its rating off the dorm, and removing it again succeeds", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		kept, removed := e.student(t), e.student(t)
		path := "/housing/dorms/" + dorm.ID.String()
		decode[DormReview](t, e.api.Put(path+"/review", kept.bearer, map[string]any{"rating": 5, "content": "Great."}), http.StatusOK)
		review := decode[DormReview](t, e.api.Put(path+"/review", removed.bearer, map[string]any{"rating": 1, "content": "Spam."}), http.StatusOK)

		author, err := e.module.RemoveContent(ctx, reportTargetDormReview, review.ID)
		if err != nil || author != removed.id {
			t.Fatalf("RemoveContent = %s, %v", author, err)
		}
		if _, err := e.module.RemoveContent(ctx, reportTargetDormReview, review.ID); err != nil {
			t.Errorf("second RemoveContent: %v", err)
		}

		got := decode[Dorm](t, e.api.Get(path), http.StatusOK)
		if got.RatingCount != 1 || got.RatingAverage != 5 {
			t.Errorf("dorm rating = %d %v, want 1 review of 5", got.RatingCount, got.RatingAverage)
		}
	})
}
