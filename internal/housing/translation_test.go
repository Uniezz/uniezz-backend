package housing

import (
	"context"
	"net/http"
	"testing"
)

func (e *testEnv) speaks(t *testing.T, s student, language string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET language = $2 WHERE id = $1", s.id, language); err != nil {
		t.Fatal(err)
	}
}

func TestReadTranslatedReview(t *testing.T) {
	ctx := context.Background()

	translated := func(t *testing.T, e *testEnv, author student) DormReview {
		t.Helper()
		dorm := e.dorm(t, e.moderator(t), nil)
		review := e.review(t, author, dorm.ID, ukrainianReview)
		if err := e.module.translateDormReview(ctx, TranslateDormReviewArgs{ReviewID: review.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		return review
	}
	list := func(t *testing.T, e *testEnv, review DormReview, headers ...any) []DormReview {
		t.Helper()
		args := append([]any{}, headers...)
		return decode[itemPage[DormReview]](t, e.api.Get("/housing/dorms/"+review.DormID.String()+"/reviews", args...), http.StatusOK).Items
	}

	cases := []struct {
		name     string
		language string
		prefix   string
	}{
		{"a polish reader gets the polish translation", "pl", "[pl] "},
		{"an english reader gets the english translation", "en", "[en] "},
		{"a russian reader gets the russian translation", "ru", "[ru] "},
		{"a belarusian reader gets the russian translation", "be", "[ru] "},
		{"a german reader gets the english translation", "de", "[en] "},
		{"a ukrainian reader gets the original", "uk", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			review := translated(t, e, e.student(t))
			reader := e.student(t)
			e.speaks(t, reader, tc.language)

			items := list(t, e, review, reader.bearer)
			if len(items) != 1 || items[0].Content != tc.prefix+ukrainianReview {
				t.Errorf("items = %+v", items)
			}
		})
	}

	t.Run("the author always gets the original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		e.speaks(t, author, "pl")
		review := translated(t, e, author)

		items := list(t, e, review, author.bearer)
		if len(items) != 1 || items[0].Content != ukrainianReview {
			t.Errorf("list: %+v", items)
		}
		again := e.review(t, author, review.DormID, ukrainianReview)
		if again.Content != ukrainianReview {
			t.Errorf("review: %q", again.Content)
		}
	})

	t.Run("a guest gets the polish translation", func(t *testing.T) {
		e := newTestEnv(t)
		review := translated(t, e, e.student(t))

		items := list(t, e, review)
		if len(items) != 1 || items[0].Content != "[pl] "+ukrainianReview {
			t.Errorf("items = %+v", items)
		}
	})

	t.Run("a review not translated yet comes as written", func(t *testing.T) {
		e := newTestEnv(t)
		dorm := e.dorm(t, e.moderator(t), nil)
		review := e.review(t, e.student(t), dorm.ID, ukrainianReview)
		reader := e.student(t)
		e.speaks(t, reader, "pl")

		items := list(t, e, review, reader.bearer)
		if len(items) != 1 || items[0].Content != ukrainianReview {
			t.Errorf("items = %+v", items)
		}
	})
}
