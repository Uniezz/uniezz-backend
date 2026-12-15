package study

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

const ukrainianReview = "Вимогливий, але справедливий викладач, іспит усний"

func (e *testEnv) review(t *testing.T, author student, professorID uuid.UUID, content string) ProfessorReview {
	t.Helper()
	return decode[ProfessorReview](t, e.api.Put("/study/professors/"+professorID.String()+"/review", author.bearer, map[string]any{"content": content}), http.StatusOK)
}

func (e *testEnv) reviewTranslations(t *testing.T, reviewID uuid.UUID) map[string]string {
	t.Helper()
	return e.textTranslations(t, "SELECT language, content FROM professor_review_translations WHERE review_id = $1", reviewID)
}

func TestTranslateProfessorReview(t *testing.T) {
	ctx := context.Background()
	kind := TranslateProfessorReviewArgs{}.Kind()

	t.Run("a review is queued and translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		r := e.review(t, e.student(t), e.professor(t), ukrainianReview)

		if n := e.translationJobs(t, kind, "reviewId", r.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
		if err := e.module.translateProfessorReview(ctx, TranslateProfessorReviewArgs{ReviewID: r.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		got := e.reviewTranslations(t, r.ID)
		if len(got) != 3 || got["pl"] != "[pl] "+ukrainianReview {
			t.Errorf("translations = %v", got)
		}
	})

	t.Run("reviewing again with new text drops translations and queues a new one", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		professorID := e.professor(t)
		r := e.review(t, author, professorID, ukrainianReview)
		if err := e.module.translateProfessorReview(ctx, TranslateProfessorReviewArgs{ReviewID: r.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		again := e.review(t, author, professorID, "Тепер іспит письмовий, але все одно справедливий")

		if again.ID != r.ID {
			t.Fatalf("review id = %v, want %v", again.ID, r.ID)
		}
		if got := e.reviewTranslations(t, r.ID); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if _, translated := e.sourceLanguage(t, "professor_reviews", r.ID); translated {
			t.Error("a changed review is still marked translated")
		}
		if n := e.translationJobs(t, kind, "reviewId", r.ID); n != 2 {
			t.Errorf("jobs = %d, want 2", n)
		}
	})

	t.Run("reviewing again with the same text keeps translations", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		professorID := e.professor(t)
		r := e.review(t, author, professorID, ukrainianReview)
		if err := e.module.translateProfessorReview(ctx, TranslateProfessorReviewArgs{ReviewID: r.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		e.review(t, author, professorID, ukrainianReview)

		if got := e.reviewTranslations(t, r.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
		if n := e.translationJobs(t, kind, "reviewId", r.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("a deleted review is not translated", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		professorID := e.professor(t)
		r := e.review(t, author, professorID, ukrainianReview)
		if rec := e.api.Delete("/study/professors/"+professorID.String()+"/review", author.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
		}

		if err := e.module.translateProfessorReview(ctx, TranslateProfessorReviewArgs{ReviewID: r.ID}); err != nil {
			t.Errorf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a deleted review")
		}
	})
}
