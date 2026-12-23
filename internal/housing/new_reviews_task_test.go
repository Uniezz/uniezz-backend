package housing

import (
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestNewDormReviews(t *testing.T) {
	e := newTestEnv(t)
	moderator := e.moderator(t)
	older, latest := e.dorm(t, moderator, nil), e.dorm(t, moderator, nil)
	author, resident := e.student(t), e.student(t)
	e.review(t, resident, older.ID, "Cicho i czysto.")
	e.review(t, resident, latest.ID, "Głośno.")
	if _, err := e.pool.Exec(t.Context(), "UPDATE dorm_reviews SET created_at = NOW() - INTERVAL '2 days' WHERE author_id = $1", resident.id); err != nil {
		t.Fatal(err)
	}
	e.review(t, author, older.ID, "Kuchnia mała.")
	e.review(t, author, latest.ID, "Blisko uczelni.")

	if err := e.module.sendNewReviews(t.Context()); err != nil {
		t.Fatalf("send new reviews: %v", err)
	}
	var dorms []uuid.UUID
	for _, n := range e.push.sent {
		if n.Event == push.EventDormReview && slices.Contains(n.RecipientIDs, author.id) {
			t.Error("the author was told about their own review")
		}
		if n.Event == push.EventDormReview && slices.Contains(n.RecipientIDs, resident.id) {
			dorms = append(dorms, *n.DormID)
		}
	}
	if !slices.Equal(dorms, []uuid.UUID{latest.ID}) {
		t.Errorf("the resident was told about %v, want one push about the latest dorm", dorms)
	}
}
