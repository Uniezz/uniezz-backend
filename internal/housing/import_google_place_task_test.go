package housing

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/apify"
	"github.com/google/uuid"
)

func mapsURL() string {
	return "https://maps.app.goo.gl/" + uuid.NewString()[:12]
}

func testPlace() apify.Place {
	score := 3.94
	published := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	older := published.AddDate(0, -1, 0)
	tag := uuid.NewString()[:8]
	return apify.Place{
		PlaceID:      "ChIJ" + tag,
		Title:        "DS Femina",
		Address:      "Radziszewskiego 17, 20-031 Lublin",
		Location:     &apify.Location{Lat: 51.2441, Lng: 22.5426},
		TotalScore:   &score,
		ReviewsCount: 214,
		ImageURLs:    []string{"https://lh5.googleusercontent.com/" + tag + "/a", "https://lh5.googleusercontent.com/" + tag + "/b"},
		Reviews: []apify.Review{
			{ReviewID: "r1-" + tag, Stars: 4, Text: "<b>Clean</b> rooms", PublishedAt: &published, ReviewImageURLs: []string{"https://lh5.googleusercontent.com/" + tag + "/c"}},
			{ReviewID: "r2-" + tag, Stars: 2, Text: ""},
			{ReviewID: "r3-" + tag, Stars: 1, Text: "Noisy", PublishedAt: &older},
		},
	}
}

func (e *testEnv) googleRows(t *testing.T, dormID uuid.UUID) (photos, reviews int) {
	t.Helper()
	ctx := context.Background()
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM dorm_photos WHERE dorm_id = $1 AND source = 'google' AND status = 'pending'", dormID).Scan(&photos); err != nil {
		t.Fatalf("count photos: %v", err)
	}
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM dorm_google_reviews WHERE dorm_id = $1", dormID).Scan(&reviews); err != nil {
		t.Fatalf("count reviews: %v", err)
	}
	return photos, reviews
}

func TestImportGooglePlace(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("fills empty details, saves anonymous reviews and photo candidates, and a rerun adds nothing", func(t *testing.T) {
		staff := e.moderator(t)
		link := mapsURL()
		e.places.set(link, testPlace())
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": link, "address": "Set by a moderator"})
		args := ImportGooglePlaceArgs{DormID: dorm.ID, ActorID: staff.id}

		for range 2 {
			if err := e.module.importGooglePlace(ctx, args); err != nil {
				t.Fatalf("importGooglePlace: %v", err)
			}
		}

		got := decode[Dorm](t, e.api.Get("/housing/dorms/"+dorm.ID.String()), http.StatusOK)
		if got.Address == nil || *got.Address != "Set by a moderator" {
			t.Errorf("address = %v, want the moderator's", got.Address)
		}
		if got.Latitude == nil || *got.Latitude != 51.2441 || got.Longitude == nil || *got.Longitude != 22.5426 {
			t.Errorf("location = %v %v", got.Latitude, got.Longitude)
		}
		if got.GoogleRating == nil || *got.GoogleRating != 3.9 || got.GoogleReviewCount == nil || *got.GoogleReviewCount != 214 {
			t.Errorf("google rating = %v %v", got.GoogleRating, got.GoogleReviewCount)
		}

		photos, reviews := e.googleRows(t, dorm.ID)
		if photos != 3 || reviews != 2 {
			t.Errorf("photos %d, reviews %d, want 3 pending photos and the 2 reviews with text", photos, reviews)
		}
		page := decode[itemPage[GoogleReview]](t, e.api.Get("/housing/dorms/"+dorm.ID.String()+"/google-reviews"), http.StatusOK)
		if len(page.Items) != 2 || page.Items[0].Content != "Clean rooms" || page.Items[0].Rating != 4 {
			t.Errorf("google reviews = %+v", page.Items)
		}
		if n := e.jobCount(t, AnnouncePhotosArgs{}.Kind(), dorm.ID); n != 1 {
			t.Errorf("announce jobs = %d, want 1 for the first run only", n)
		}
	})

	t.Run("a photo that fails to download is skipped", func(t *testing.T) {
		staff := e.moderator(t)
		link := mapsURL()
		place := testPlace()
		e.places.set(link, place)
		e.media.mu.Lock()
		e.media.broken = map[string]bool{place.ImageURLs[0]: true}
		e.media.mu.Unlock()
		t.Cleanup(func() {
			e.media.mu.Lock()
			e.media.broken = nil
			e.media.mu.Unlock()
		})
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": link})

		if err := e.module.importGooglePlace(ctx, ImportGooglePlaceArgs{DormID: dorm.ID, ActorID: staff.id}); err != nil {
			t.Fatalf("importGooglePlace: %v", err)
		}
		if photos, _ := e.googleRows(t, dorm.ID); photos != 2 {
			t.Errorf("photos = %d, want 2", photos)
		}
	})

	t.Run("a link changed while the import ran writes nothing", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": mapsURL()})

		found, err := e.module.dorms.fillFromGoogle(ctx, dorm.ID, mapsURL(), googleFields{PlaceID: "p", ReviewCount: 1})
		if err != nil || found {
			t.Errorf("fillFromGoogle with a stale link = %v, %v; want false, nil", found, err)
		}
		got := decode[Dorm](t, e.api.Get("/housing/dorms/"+dorm.ID.String()), http.StatusOK)
		if got.GoogleReviewCount != nil {
			t.Errorf("googleReviewCount = %d, want null", *got.GoogleReviewCount)
		}
	})

	t.Run("a place apify cannot find fails the job for good", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": mapsURL()})
		err := e.module.importGooglePlace(ctx, ImportGooglePlaceArgs{DormID: dorm.ID, ActorID: staff.id})
		if !errors.Is(err, apify.ErrPlaceNotFound) {
			t.Errorf("err = %v, want ErrPlaceNotFound", err)
		}
	})

	t.Run("without an apify token nothing is called", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": mapsURL()})
		e.places.mu.Lock()
		e.places.enabled = false
		calls := e.places.calls
		e.places.mu.Unlock()
		t.Cleanup(func() {
			e.places.mu.Lock()
			e.places.enabled = true
			e.places.mu.Unlock()
		})

		if err := e.module.importGooglePlace(ctx, ImportGooglePlaceArgs{DormID: dorm.ID, ActorID: staff.id}); err != nil {
			t.Fatalf("importGooglePlace: %v", err)
		}
		e.places.mu.Lock()
		defer e.places.mu.Unlock()
		if e.places.calls != calls {
			t.Errorf("apify was called without a token")
		}
	})
}

func TestGoogleImportTriggers(t *testing.T) {
	e := newTestEnv(t)
	kind := ImportGooglePlaceArgs{}.Kind()

	t.Run("a dorm created with a link queues an import, one without does not", func(t *testing.T) {
		staff := e.moderator(t)
		with := e.dorm(t, staff, map[string]any{"googleMapsUrl": mapsURL()})
		without := e.dorm(t, staff, nil)
		if n := e.jobCount(t, kind, with.ID); n != 1 {
			t.Errorf("imports for a dorm with a link = %d, want 1", n)
		}
		if n := e.jobCount(t, kind, without.ID); n != 0 {
			t.Errorf("imports for a dorm without a link = %d, want 0", n)
		}
	})

	t.Run("only a new link queues another import and drops the old google reviews", func(t *testing.T) {
		staff := e.moderator(t)
		link := mapsURL()
		e.places.set(link, testPlace())
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": link})
		if err := e.module.importGooglePlace(context.Background(), ImportGooglePlaceArgs{DormID: dorm.ID, ActorID: staff.id}); err != nil {
			t.Fatalf("importGooglePlace: %v", err)
		}
		path := "/housing/dorms/" + dorm.ID.String()
		body := map[string]any{"name": dorm.Name, "universityIds": []string{}, "googleMapsUrl": link}

		decode[Dorm](t, e.api.Put(path, staff.bearer, body), http.StatusOK)
		if n := e.jobCount(t, kind, dorm.ID); n != 1 {
			t.Errorf("imports after the same link = %d, want 1", n)
		}

		body["googleMapsUrl"] = mapsURL()
		decode[Dorm](t, e.api.Put(path, staff.bearer, body), http.StatusOK)
		if n := e.jobCount(t, kind, dorm.ID); n != 2 {
			t.Errorf("imports after a new link = %d, want 2", n)
		}
		if _, reviews := e.googleRows(t, dorm.ID); reviews != 0 {
			t.Errorf("google reviews of the old link = %d, want 0", reviews)
		}
	})

	t.Run("a moderator reruns the import, which needs a link", func(t *testing.T) {
		staff := e.moderator(t)
		with := e.dorm(t, staff, map[string]any{"googleMapsUrl": mapsURL()})
		without := e.dorm(t, staff, nil)

		if rec := e.api.Post("/housing/dorms/"+with.ID.String()+"/google-import", staff.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if n := e.jobCount(t, kind, with.ID); n != 2 {
			t.Errorf("imports = %d, want 2", n)
		}
		expectError(t, e.api.Post("/housing/dorms/"+without.ID.String()+"/google-import", staff.bearer), http.StatusConflict, "no_maps_url")
		expectError(t, e.api.Post("/housing/dorms/"+uuid.NewString()+"/google-import", staff.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("a student cannot rerun the import", func(t *testing.T) {
		s := e.student(t)
		expectError(t, e.api.Post("/housing/dorms/"+uuid.NewString()+"/google-import", s.bearer), http.StatusForbidden, "forbidden")
	})
}

func TestDeleteGoogleReview(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a hidden review stays hidden after another import", func(t *testing.T) {
		staff := e.moderator(t)
		link := mapsURL()
		e.places.set(link, testPlace())
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": link})
		args := ImportGooglePlaceArgs{DormID: dorm.ID, ActorID: staff.id}
		if err := e.module.importGooglePlace(context.Background(), args); err != nil {
			t.Fatalf("importGooglePlace: %v", err)
		}
		path := "/housing/dorms/" + dorm.ID.String() + "/google-reviews"
		page := decode[itemPage[GoogleReview]](t, e.api.Get(path), http.StatusOK)
		if len(page.Items) != 2 {
			t.Fatalf("google reviews = %d, want 2", len(page.Items))
		}

		for range 2 {
			if rec := e.api.Delete("/housing/google-reviews/"+page.Items[0].ID.String(), staff.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d", rec.Code)
			}
		}
		if err := e.module.importGooglePlace(context.Background(), args); err != nil {
			t.Fatalf("importGooglePlace: %v", err)
		}
		after := decode[itemPage[GoogleReview]](t, e.api.Get(path), http.StatusOK)
		if len(after.Items) != 1 || after.Items[0].ID == page.Items[0].ID {
			t.Errorf("google reviews after hiding = %+v", after.Items)
		}
	})

	t.Run("a student cannot delete a google review", func(t *testing.T) {
		s := e.student(t)
		expectError(t, e.api.Delete("/housing/google-reviews/"+uuid.NewString(), s.bearer), http.StatusForbidden, "forbidden")
	})
}
