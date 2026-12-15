package housing

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

const ukrainianReview = "Тихі поверхи, але кухня одна на тридцять людей."

func (e *testEnv) review(t *testing.T, author student, dormID uuid.UUID, content string) DormReview {
	t.Helper()
	return decode[DormReview](t, e.api.Put("/housing/dorms/"+dormID.String()+"/review", author.bearer, map[string]any{"rating": 4, "content": content}), http.StatusOK)
}

func (e *testEnv) reviewTranslations(t *testing.T, reviewID uuid.UUID) map[string]string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT language, content FROM dorm_review_translations WHERE review_id = $1", reviewID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var lang, content string
		if err := rows.Scan(&lang, &content); err != nil {
			t.Fatal(err)
		}
		out[lang] = content
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *testEnv) reviewLanguage(t *testing.T, reviewID uuid.UUID) (*string, bool) {
	t.Helper()
	var lang *string
	var translated bool
	err := e.pool.QueryRow(context.Background(), "SELECT language, translated_at IS NOT NULL FROM dorm_reviews WHERE id = $1", reviewID).Scan(&lang, &translated)
	if err != nil {
		t.Fatal(err)
	}
	return lang, translated
}

func (e *testEnv) translationJobs(t *testing.T, reviewID uuid.UUID) int {
	t.Helper()
	var n int
	err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM jobs WHERE kind = $1 AND payload->>'reviewId' = $2",
		TranslateDormReviewArgs{}.Kind(), reviewID.String()).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTranslateDormReview(t *testing.T) {
	ctx := context.Background()

	t.Run("a new review is queued and translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		dorm := e.dorm(t, e.moderator(t), nil)
		review := e.review(t, e.student(t), dorm.ID, ukrainianReview)

		if n := e.translationJobs(t, review.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
		if err := e.module.translateDormReview(ctx, TranslateDormReviewArgs{ReviewID: review.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		got := e.reviewTranslations(t, review.ID)
		if len(got) != 3 || got["pl"] != "[pl] "+ukrainianReview {
			t.Errorf("translations = %v", got)
		}
		if _, ok := got["uk"]; ok {
			t.Error("the source language was translated")
		}
		lang, translated := e.reviewLanguage(t, review.ID)
		if lang == nil || *lang != "uk" || !translated {
			t.Errorf("language = %v, translated = %v", lang, translated)
		}
	})

	t.Run("a retry does not pay again for languages already stored", func(t *testing.T) {
		e := newTestEnv(t)
		dorm := e.dorm(t, e.moderator(t), nil)
		review := e.review(t, e.student(t), dorm.ID, ukrainianReview)

		e.words.failOn = translate.English
		if err := e.module.translateDormReview(ctx, TranslateDormReviewArgs{ReviewID: review.ID}); err == nil {
			t.Fatal("translate: want an error while google is down")
		}
		if _, translated := e.reviewLanguage(t, review.ID); translated {
			t.Error("a failed review was marked translated")
		}

		e.words.failOn = ""
		e.words.calls = nil
		if err := e.module.translateDormReview(ctx, TranslateDormReviewArgs{ReviewID: review.ID}); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := e.words.targets(); slices.Contains(got, translate.Polish) {
			t.Errorf("retry translated %v, pl was already stored", got)
		}
		if got := e.reviewTranslations(t, review.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("reviewing again with new text drops translations and queues a new one", func(t *testing.T) {
		e := newTestEnv(t)
		dorm := e.dorm(t, e.moderator(t), nil)
		author := e.student(t)
		review := e.review(t, author, dorm.ID, ukrainianReview)
		if err := e.module.translateDormReview(ctx, TranslateDormReviewArgs{ReviewID: review.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		e.review(t, author, dorm.ID, "Після ремонту стало набагато краще.")

		if got := e.reviewTranslations(t, review.ID); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if _, translated := e.reviewLanguage(t, review.ID); translated {
			t.Error("a changed review is still marked translated")
		}
		if n := e.translationJobs(t, review.ID); n != 2 {
			t.Errorf("jobs = %d, want 2", n)
		}
	})

	t.Run("reviewing again with the same text keeps translations", func(t *testing.T) {
		e := newTestEnv(t)
		dorm := e.dorm(t, e.moderator(t), nil)
		author := e.student(t)
		review := e.review(t, author, dorm.ID, ukrainianReview)
		if err := e.module.translateDormReview(ctx, TranslateDormReviewArgs{ReviewID: review.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}

		e.review(t, author, dorm.ID, ukrainianReview)

		if got := e.reviewTranslations(t, review.ID); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
		if n := e.translationJobs(t, review.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("a translation of old text is not stored after the review changed", func(t *testing.T) {
		e := newTestEnv(t)
		dorm := e.dorm(t, e.moderator(t), nil)
		review := e.review(t, e.student(t), dorm.ID, ukrainianReview)

		stored, err := e.module.translations.saveReview(ctx, review.ID, "old text", "pl", "x")
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		if stored || len(e.reviewTranslations(t, review.ID)) != 0 {
			t.Error("a translation of text the review no longer has was stored")
		}
	})

	t.Run("a deleted review needs no translation", func(t *testing.T) {
		e := newTestEnv(t)
		if err := e.module.translateDormReview(ctx, TranslateDormReviewArgs{ReviewID: uuid.New()}); err != nil {
			t.Errorf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a missing review")
		}
	})
}
