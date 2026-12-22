package study

import (
	"context"
	"net/http"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

func (e *testEnv) challenge(t *testing.T, action rewards.Action) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `
		INSERT INTO challenges (action, target, period, reward, texts)
		VALUES ($1, 1000, 'once', 0, '{"pl": {"title": "Test"}}') RETURNING id`, action).Scan(&id); err != nil {
		t.Fatalf("insert challenge: %v", err)
	}
	t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), "DELETE FROM challenges WHERE id = $1", id) })
	return id
}

func (e *testEnv) challengeProgress(t *testing.T, userID, challengeID uuid.UUID) int {
	t.Helper()
	var progress int
	if err := e.pool.QueryRow(context.Background(),
		"SELECT COALESCE(SUM(progress), 0)::int FROM challenge_progress WHERE user_id = $1 AND challenge_id = $2", userID, challengeID).Scan(&progress); err != nil {
		t.Fatal(err)
	}
	return progress
}

func (e *testEnv) coins(t *testing.T, userID uuid.UUID, reason rewards.Reason) int {
	t.Helper()
	var coins int
	if err := e.pool.QueryRow(context.Background(),
		"SELECT COALESCE(SUM(amount), 0)::int FROM coin_grants WHERE user_id = $1 AND reason = $2", userID, reason).Scan(&coins); err != nil {
		t.Fatal(err)
	}
	return coins
}

func TestChallengeActions(t *testing.T) {
	e := newTestEnv(t)

	t.Run("an uploaded file counts", func(t *testing.T) {
		challenge := e.challenge(t, rewards.ActionFileUploaded)
		owner := e.student(t)
		course := e.course(t, owner, nil)

		e.file(t, owner, course.ID, "Final exam")
		e.file(t, owner, course.ID, "Midterm")
		if got := e.challengeProgress(t, owner.id, challenge); got != 2 {
			t.Errorf("progress = %d, want 2", got)
		}
		if got := e.coins(t, owner.id, rewards.ReasonFileUploaded); got != 20 {
			t.Errorf("coins = %d, want 20 for two files", got)
		}
	})

	t.Run("rating a course counts once, however often the rating changes", func(t *testing.T) {
		challenge := e.challenge(t, rewards.ActionCourseRated)
		owner := e.student(t)
		course := e.course(t, owner, nil)

		for _, rating := range []int{2, 5} {
			decode[Course](t, e.api.Put("/study/courses/"+course.ID.String()+"/rating", owner.bearer, map[string]any{"rating": rating}), http.StatusOK)
		}
		if got := e.challengeProgress(t, owner.id, challenge); got != 1 {
			t.Errorf("progress = %d, want 1", got)
		}
		if got := e.coins(t, owner.id, rewards.ReasonCourseRated); got != 10 {
			t.Errorf("coins = %d, want 10", got)
		}
	})

	t.Run("rating a professor pays once, however often the rating changes", func(t *testing.T) {
		challenge := e.challenge(t, rewards.ActionProfessorRated)
		student := e.student(t)
		path := "/study/professors/" + e.professor(t).String() + "/rating"

		for _, rating := range []int{2, 5} {
			decode[Professor](t, e.api.Put(path, student.bearer, map[string]any{"rating": rating}), http.StatusOK)
		}
		if got := e.challengeProgress(t, student.id, challenge); got != 1 {
			t.Errorf("progress = %d, want 1", got)
		}
		if got := e.coins(t, student.id, rewards.ReasonProfessorRated); got != 10 {
			t.Errorf("coins = %d, want 10", got)
		}
	})

	t.Run("rating a course again after removing the rating does not count again", func(t *testing.T) {
		challenge := e.challenge(t, rewards.ActionCourseRated)
		owner := e.student(t)
		course := e.course(t, owner, nil)
		path := "/study/courses/" + course.ID.String() + "/rating"

		for range 2 {
			decode[Course](t, e.api.Put(path, owner.bearer, map[string]any{"rating": 4}), http.StatusOK)
			if rec := e.api.Delete(path, owner.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
			}
		}
		got := decode[Course](t, e.api.Put(path, owner.bearer, map[string]any{"rating": 2}), http.StatusOK)
		if got.RatingCount != 1 || got.RatingAverage != 2 {
			t.Errorf("course = count %d, average %v", got.RatingCount, got.RatingAverage)
		}
		if progress := e.challengeProgress(t, owner.id, challenge); progress != 1 {
			t.Errorf("progress = %d, want 1", progress)
		}
		if coins := e.coins(t, owner.id, rewards.ReasonCourseRated); coins != 10 {
			t.Errorf("coins = %d, want 10", coins)
		}
	})
}
