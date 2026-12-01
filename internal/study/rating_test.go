package study

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestDeleteMyCourseRating(t *testing.T) {
	e := newTestEnv(t)

	t.Run("removing a rating takes it out of the average", func(t *testing.T) {
		author := e.student(t)
		rater := e.student(t)
		course := e.course(t, author, nil)
		path := "/study/courses/" + course.ID.String() + "/rating"
		decode[Course](t, e.api.Put(path, author.bearer, map[string]any{"rating": 2}), http.StatusOK)
		decode[Course](t, e.api.Put(path, rater.bearer, map[string]any{"rating": 4}), http.StatusOK)

		if rec := e.api.Delete(path, rater.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
		}
		got := decode[Course](t, e.api.Get("/study/courses/"+course.ID.String(), rater.bearer), http.StatusOK)
		if got.RatingCount != 1 || got.RatingAverage != 2 || got.MyRating != nil {
			t.Errorf("course = count %d, average %v, mine %v", got.RatingCount, got.RatingAverage, ratingOf(got.MyRating))
		}
	})

	t.Run("removing a rating that is already gone succeeds", func(t *testing.T) {
		author := e.student(t)
		course := e.course(t, author, nil)
		for _, path := range []string{
			"/study/courses/" + course.ID.String() + "/rating",
			"/study/courses/" + uuid.NewString() + "/rating",
		} {
			if rec := e.api.Delete(path, author.bearer); rec.Code != http.StatusNoContent {
				t.Errorf("delete %s = %d: %s", path, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("rating and removing at once keep the counters equal to the rows", func(t *testing.T) {
		author := e.student(t)
		course := e.course(t, author, nil)
		path := "/study/courses/" + course.ID.String() + "/rating"
		raters := make([]student, 5)
		for i := range raters {
			raters[i] = e.student(t)
		}
		var wg sync.WaitGroup
		for i, rater := range raters {
			wg.Go(func() { e.api.Put(path, rater.bearer, map[string]any{"rating": 1 + i%5}) })
			wg.Go(func() { e.api.Delete(path, rater.bearer) })
		}
		wg.Wait()

		var count, sum, rows, rowSum int
		err := e.pool.QueryRow(context.Background(), `
			SELECT c.rating_count, c.rating_sum, COUNT(r.rating), COALESCE(SUM(r.rating), 0)
			FROM courses c LEFT JOIN course_ratings r ON r.course_id = c.id
			WHERE c.id = $1 GROUP BY c.id`, course.ID).Scan(&count, &sum, &rows, &rowSum)
		if err != nil {
			t.Fatal(err)
		}
		if count != rows || sum != rowSum {
			t.Fatalf("counters %d/%d, rows %d/%d", count, sum, rows, rowSum)
		}
	})
}

func TestDeleteMyProfessorRating(t *testing.T) {
	e := newTestEnv(t)

	t.Run("removing a rating takes it out of the average", func(t *testing.T) {
		rater := e.student(t)
		other := e.student(t)
		id := e.professor(t)
		path := "/study/professors/" + id.String() + "/rating"
		decode[Professor](t, e.api.Put(path, other.bearer, map[string]any{"rating": 5}), http.StatusOK)
		decode[Professor](t, e.api.Put(path, rater.bearer, map[string]any{"rating": 1}), http.StatusOK)

		if rec := e.api.Delete(path, rater.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
		}
		got := decode[Professor](t, e.api.Get("/study/professors/"+id.String(), rater.bearer), http.StatusOK)
		if got.RatingCount != 1 || got.RatingAverage != 5 || got.MyRating != nil {
			t.Errorf("professor = count %d, average %v, mine %v", got.RatingCount, got.RatingAverage, ratingOf(got.MyRating))
		}
	})

	t.Run("a professor who left the list can still lose the rating", func(t *testing.T) {
		rater := e.student(t)
		id := e.professor(t)
		path := "/study/professors/" + id.String() + "/rating"
		decode[Professor](t, e.api.Put(path, rater.bearer, map[string]any{"rating": 3}), http.StatusOK)
		if _, err := e.pool.Exec(context.Background(), "UPDATE professors SET active = false WHERE id = $1", id); err != nil {
			t.Fatal(err)
		}

		if rec := e.api.Delete(path, rater.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
		}
		var count int
		if err := e.pool.QueryRow(context.Background(), "SELECT rating_count FROM professors WHERE id = $1", id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("rating_count = %d, want 0", count)
		}
	})

	t.Run("removing a rating that is already gone succeeds", func(t *testing.T) {
		rater := e.student(t)
		if rec := e.api.Delete("/study/professors/"+uuid.NewString()+"/rating", rater.bearer); rec.Code != http.StatusNoContent {
			t.Errorf("delete = %d: %s", rec.Code, rec.Body.String())
		}
	})
}
