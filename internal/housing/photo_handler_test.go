package housing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) staffPhoto(t *testing.T, staff student, dormID uuid.UUID) DormPhoto {
	t.Helper()
	body := map[string]any{"mediaId": e.upload(t, staff.id)}
	return decode[DormPhoto](t, e.api.Post("/housing/dorms/"+dormID.String()+"/photos", staff.bearer, body), http.StatusCreated)
}

func (e *testEnv) proposal(t *testing.T, s student, dormID uuid.UUID) DormPhoto {
	t.Helper()
	body := map[string]any{"mediaId": e.upload(t, s.id)}
	return decode[DormPhoto](t, e.api.Post("/housing/dorms/"+dormID.String()+"/photos/proposals", s.bearer, body), http.StatusCreated)
}

func photoIDs(photos []DormPhoto) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(photos))
	for _, p := range photos {
		ids = append(ids, p.ID)
	}
	return ids
}

func TestAddDormPhoto(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a moderator's photo is approved at once and becomes the cover", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		photo := e.staffPhoto(t, staff, dorm.ID)
		if photo.Status != PhotoStatusApproved || photo.Source != PhotoSourceStaff || photo.DormID != dorm.ID || photo.URL == "" {
			t.Errorf("photo = %+v", photo)
		}

		page := decode[itemPage[DormPhoto]](t, e.api.Get("/housing/dorms/"+dorm.ID.String()+"/photos"), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].ID != photo.ID {
			t.Errorf("photos = %+v", page.Items)
		}
		got := decode[Dorm](t, e.api.Get("/housing/dorms/"+dorm.ID.String()), http.StatusOK)
		if got.CoverURL == nil || *got.CoverURL != photo.URL {
			t.Errorf("coverUrl = %v, want %s", got.CoverURL, photo.URL)
		}
	})

	t.Run("a student cannot add a photo directly", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		s := e.student(t)
		rec := e.api.Post("/housing/dorms/"+dorm.ID.String()+"/photos", s.bearer, map[string]any{"mediaId": e.upload(t, s.id)})
		expectError(t, rec, http.StatusForbidden, "forbidden")
	})

	t.Run("an upload of someone else is invalid media", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		other := e.student(t)
		rec := e.api.Post("/housing/dorms/"+dorm.ID.String()+"/photos", staff.bearer, map[string]any{"mediaId": e.upload(t, other.id)})
		expectError(t, rec, http.StatusBadRequest, "invalid_media")
	})

	t.Run("a photo of an unknown dorm is 404", func(t *testing.T) {
		staff := e.moderator(t)
		rec := e.api.Post("/housing/dorms/"+uuid.NewString()+"/photos", staff.bearer, map[string]any{"mediaId": e.upload(t, staff.id)})
		expectError(t, rec, http.StatusNotFound, "not_found")
	})
}

func TestProposeDormPhoto(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a proposal waits for a moderator and queues a telegram notice", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		s := e.student(t)
		photo := e.proposal(t, s, dorm.ID)
		if photo.Status != PhotoStatusPending || photo.Source != PhotoSourceStudent {
			t.Errorf("photo = %+v", photo)
		}

		page := decode[itemPage[DormPhoto]](t, e.api.Get("/housing/dorms/"+dorm.ID.String()+"/photos"), http.StatusOK)
		if len(page.Items) != 0 {
			t.Errorf("public photos = %+v, want none", page.Items)
		}
		if got := decode[Dorm](t, e.api.Get("/housing/dorms/"+dorm.ID.String()), http.StatusOK); got.CoverURL != nil {
			t.Errorf("coverUrl = %v, want null", *got.CoverURL)
		}
		if n := e.jobCount(t, AnnouncePhotosArgs{}.Kind(), dorm.ID); n != 1 {
			t.Errorf("announce jobs = %d, want 1", n)
		}
	})

	t.Run("proposing without a session is 401", func(t *testing.T) {
		rec := e.api.Post("/housing/dorms/"+uuid.NewString()+"/photos/proposals", map[string]any{"mediaId": uuid.NewString()})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", rec.Code)
		}
	})
}

func TestApproveDormPhoto(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a moderator sees the proposal as pending and approves it", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		photo := e.proposal(t, e.student(t), dorm.ID)

		pending := decode[itemPage[DormPhoto]](t, e.api.Get("/housing/photos/pending?limit=50", staff.bearer), http.StatusOK)
		if !slices.Contains(photoIDs(pending.Items), photo.ID) {
			t.Fatalf("pending photos do not include %s", photo.ID)
		}

		for range 2 {
			approved := decode[DormPhoto](t, e.api.Put("/housing/photos/"+photo.ID.String()+"/approval", staff.bearer), http.StatusOK)
			if approved.Status != PhotoStatusApproved {
				t.Errorf("status = %s", approved.Status)
			}
		}
		page := decode[itemPage[DormPhoto]](t, e.api.Get("/housing/dorms/"+dorm.ID.String()+"/photos"), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].ID != photo.ID {
			t.Errorf("public photos = %+v", page.Items)
		}
	})

	t.Run("approving an unknown photo is 404", func(t *testing.T) {
		staff := e.moderator(t)
		expectError(t, e.api.Put("/housing/photos/"+uuid.NewString()+"/approval", staff.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("a student cannot see or approve pending photos", func(t *testing.T) {
		s := e.student(t)
		expectError(t, e.api.Get("/housing/photos/pending", s.bearer), http.StatusForbidden, "forbidden")
		expectError(t, e.api.Put("/housing/photos/"+uuid.NewString()+"/approval", s.bearer), http.StatusForbidden, "forbidden")
	})
}

func TestDeleteDormPhoto(t *testing.T) {
	e := newTestEnv(t)

	t.Run("rejecting a proposal deletes it with its image, and deleting again succeeds", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		photo := e.proposal(t, e.student(t), dorm.ID)
		var mediaID uuid.UUID
		if err := e.pool.QueryRow(context.Background(), "SELECT media_id FROM dorm_photos WHERE id = $1", photo.ID).Scan(&mediaID); err != nil {
			t.Fatalf("read photo: %v", err)
		}

		for range 2 {
			if rec := e.api.Delete("/housing/photos/"+photo.ID.String(), staff.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
		var left int
		if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM media WHERE id = $1", mediaID).Scan(&left); err != nil {
			t.Fatalf("read media: %v", err)
		}
		if left != 0 {
			t.Errorf("media rows left = %d, want 0", left)
		}
	})

	t.Run("a student cannot delete a photo", func(t *testing.T) {
		s := e.student(t)
		expectError(t, e.api.Delete("/housing/photos/"+uuid.NewString(), s.bearer), http.StatusForbidden, "forbidden")
	})
}

func (e *testEnv) allPhotos(t *testing.T, dormID uuid.UUID, limit int) []DormPhoto {
	t.Helper()
	var all []DormPhoto
	cursor := ""
	for range 10 {
		url := "/housing/dorms/" + dormID.String() + "/photos?limit=" + strconv.Itoa(limit)
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		page := decode[itemPage[DormPhoto]](t, e.api.Get(url), http.StatusOK)
		all = append(all, page.Items...)
		if page.NextCursor == nil {
			return all
		}
		cursor = *page.NextCursor
	}
	t.Fatalf("photos did not end after 10 pages")
	return nil
}

func TestDormPhotoCover(t *testing.T) {
	e := newTestEnv(t)

	coverURL := func(t *testing.T, dormID uuid.UUID) string {
		t.Helper()
		got := decode[Dorm](t, e.api.Get("/housing/dorms/"+dormID.String()), http.StatusOK)
		if got.CoverURL == nil {
			return ""
		}
		return *got.CoverURL
	}
	setCover := func(t *testing.T, staff student, photoID uuid.UUID) {
		t.Helper()
		if rec := e.api.Put("/housing/photos/"+photoID.String()+"/cover", staff.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("set cover: expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
	}
	unsetCover := func(t *testing.T, staff student, photoID uuid.UUID) {
		t.Helper()
		if rec := e.api.Delete("/housing/photos/"+photoID.String()+"/cover", staff.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("unset cover: expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	t.Run("a chosen cover comes first on every page size and unsetting it goes back to the newest", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		oldest, middle, newest := e.staffPhoto(t, staff, dorm.ID), e.staffPhoto(t, staff, dorm.ID), e.staffPhoto(t, staff, dorm.ID)

		for range 2 {
			setCover(t, staff, oldest.ID)
		}
		if got := coverURL(t, dorm.ID); got != oldest.URL {
			t.Errorf("coverUrl = %s, want the chosen %s", got, oldest.URL)
		}
		want := []uuid.UUID{oldest.ID, newest.ID, middle.ID}
		for _, limit := range []int{1, 2, 20} {
			photos := e.allPhotos(t, dorm.ID, limit)
			if got := photoIDs(photos); !slices.Equal(got, want) {
				t.Errorf("limit %d: photos = %v, want %v", limit, got, want)
			}
			if !photos[0].IsCover || photos[1].IsCover || photos[2].IsCover {
				t.Errorf("limit %d: isCover flags = %v %v %v", limit, photos[0].IsCover, photos[1].IsCover, photos[2].IsCover)
			}
		}

		setCover(t, staff, middle.ID)
		if got := coverURL(t, dorm.ID); got != middle.URL {
			t.Errorf("coverUrl = %s, want the new choice %s", got, middle.URL)
		}

		for range 2 {
			unsetCover(t, staff, middle.ID)
		}
		if got := coverURL(t, dorm.ID); got != newest.URL {
			t.Errorf("coverUrl = %s, want the newest %s", got, newest.URL)
		}
		if got := photoIDs(e.allPhotos(t, dorm.ID, 20)); !slices.Equal(got, []uuid.UUID{newest.ID, middle.ID, oldest.ID}) {
			t.Errorf("photos = %v, want newest first", got)
		}
	})

	t.Run("deleting the chosen cover goes back to the newest photo", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		oldest, newest := e.staffPhoto(t, staff, dorm.ID), e.staffPhoto(t, staff, dorm.ID)
		setCover(t, staff, oldest.ID)

		if rec := e.api.Delete("/housing/photos/"+oldest.ID.String(), staff.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete: expected 204, got %d", rec.Code)
		}
		if got := coverURL(t, dorm.ID); got != newest.URL {
			t.Errorf("coverUrl = %s, want %s", got, newest.URL)
		}
	})

	t.Run("a dorm with a chosen cover can be deleted", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		setCover(t, staff, e.staffPhoto(t, staff, dorm.ID).ID)

		if _, err := e.pool.Exec(context.Background(), "DELETE FROM dorms WHERE id = $1", dorm.ID); err != nil {
			t.Fatalf("delete dorm: %v", err)
		}
	})

	t.Run("a pending or unknown photo cannot be the cover", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		pending := e.proposal(t, e.student(t), dorm.ID)

		expectError(t, e.api.Put("/housing/photos/"+pending.ID.String()+"/cover", staff.bearer), http.StatusNotFound, "not_found")
		expectError(t, e.api.Put("/housing/photos/"+uuid.NewString()+"/cover", staff.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("only moderators and admins choose the cover", func(t *testing.T) {
		s := e.student(t)
		id := uuid.NewString()
		expectError(t, e.api.Put("/housing/photos/"+id+"/cover", s.bearer), http.StatusForbidden, "forbidden")
		expectError(t, e.api.Delete("/housing/photos/"+id+"/cover", s.bearer), http.StatusForbidden, "forbidden")
		for _, rec := range []*httptest.ResponseRecorder{e.api.Put("/housing/photos/" + id + "/cover"), e.api.Delete("/housing/photos/" + id + "/cover")} {
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("expected 401, got %d", rec.Code)
			}
		}
	})
}
