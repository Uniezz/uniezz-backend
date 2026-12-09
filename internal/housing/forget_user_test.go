package housing

import (
	"context"
	"net/http"
	"testing"
)

func TestForgetUser(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a deleted student's reviews leave the counters and their photos leave storage", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		leaving, staying := e.student(t), e.student(t)
		path := "/housing/dorms/" + dorm.ID.String()
		decode[DormReview](t, e.api.Put(path+"/review", leaving.bearer, map[string]any{"rating": 1, "content": "Bye."}), http.StatusOK)
		decode[DormReview](t, e.api.Put(path+"/review", staying.bearer, map[string]any{"rating": 4, "content": "Stay."}), http.StatusOK)
		pending := e.proposal(t, leaving, dorm.ID)
		approved := e.proposal(t, leaving, dorm.ID)
		decode[DormPhoto](t, e.api.Put("/housing/photos/"+approved.ID.String()+"/approval", staff.bearer), http.StatusOK)
		kept := e.proposal(t, staying, dorm.ID)

		if err := e.module.ForgetUser(ctx, leaving.id); err != nil {
			t.Fatalf("ForgetUser: %v", err)
		}

		got := decode[Dorm](t, e.api.Get(path), http.StatusOK)
		if got.RatingCount != 1 || got.RatingAverage != 4 {
			t.Errorf("dorm rating = %d %v, want only the staying review", got.RatingCount, got.RatingAverage)
		}
		var photos, media int
		if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM dorm_photos WHERE id = ANY($1)", []any{pending.ID, approved.ID, kept.ID}).Scan(&photos); err != nil {
			t.Fatalf("count photos: %v", err)
		}
		if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM media WHERE owner_user_id = $1", leaving.id).Scan(&media); err != nil {
			t.Fatalf("count media: %v", err)
		}
		if photos != 1 || media != 0 {
			t.Errorf("photos left %d (want the other student's 1), media of the leaver %d (want 0)", photos, media)
		}
		if _, err := e.pool.Exec(ctx, "DELETE FROM users WHERE id = $1", leaving.id); err != nil {
			t.Errorf("the user row cannot be deleted after ForgetUser: %v", err)
		}
	})
}
