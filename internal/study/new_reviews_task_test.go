package study

import (
	"net/http"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestNewProfessorReviews(t *testing.T) {
	e := newTestEnv(t)
	professor, quiet := e.professor(t), e.professor(t)
	author, rated, reviewed, blocked, stranger := e.student(t), e.student(t), e.student(t), e.student(t), e.student(t)
	for _, s := range []student{author, rated, blocked} {
		for _, id := range []uuid.UUID{professor, quiet} {
			decode[Professor](t, e.api.Put("/study/professors/"+id.String()+"/rating", s.bearer, map[string]any{"rating": 5}), http.StatusOK)
		}
	}
	e.review(t, reviewed, professor, "Dobrze tłumaczy.")
	e.review(t, stranger, quiet, "Dawno temu.")
	if _, err := e.pool.Exec(t.Context(), "UPDATE professor_reviews SET created_at = NOW() - INTERVAL '2 days' WHERE author_id = ANY($1)", []uuid.UUID{reviewed.id, stranger.id}); err != nil {
		t.Fatal(err)
	}
	e.review(t, author, professor, "Wymagający, ale uczciwy.")
	e.block(t, blocked.id, author.id)

	if err := e.module.sendNewReviews(t.Context()); err != nil {
		t.Fatalf("send new reviews: %v", err)
	}
	var got []uuid.UUID
	for _, n := range e.push.notices() {
		if n.Event != push.EventProfessorReview {
			continue
		}
		if n.ActorID != uuid.Nil {
			t.Error("the push names who wrote the review")
		}
		if *n.ProfessorID == quiet {
			t.Error("an old review was announced")
		}
		if *n.ProfessorID == professor {
			got = append(got, n.RecipientIDs...)
		}
	}
	if len(got) != 2 || !slices.Contains(got, rated.id) || !slices.Contains(got, reviewed.id) {
		t.Errorf("the push went to %v, want those who rated or reviewed before", got)
	}
}
