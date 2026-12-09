package housing

import (
	"context"
	"net/http"
	"testing"
)

func TestCreateDorm(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a moderator adds a dorm with every detail", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, map[string]any{
			"name":            "  DS   Femina ",
			"address":         "Radziszewskiego 17, Lublin",
			"latitude":        51.2441,
			"longitude":       22.5426,
			"description":     "<b>Seven</b> floors.",
			"priceMin":        550,
			"priceMax":        900,
			"pricesCheckedOn": "2026-10-01",
			"googleMapsUrl":   "https://maps.app.goo.gl/abc123#x",
		})

		if dorm.Name != "DS Femina" || dorm.Address == nil || *dorm.Address != "Radziszewskiego 17, Lublin" {
			t.Errorf("name or address = %q %v", dorm.Name, dorm.Address)
		}
		if dorm.Description == nil || *dorm.Description != "Seven floors." {
			t.Errorf("description = %v", dorm.Description)
		}
		if dorm.Latitude == nil || *dorm.Latitude != 51.2441 || dorm.Longitude == nil || *dorm.Longitude != 22.5426 {
			t.Errorf("location = %v %v", dorm.Latitude, dorm.Longitude)
		}
		if dorm.PriceMin == nil || *dorm.PriceMin != 550 || dorm.PriceMax == nil || *dorm.PriceMax != 900 ||
			dorm.PricesCheckedOn == nil || *dorm.PricesCheckedOn != "2026-10-01" {
			t.Errorf("prices = %v %v %v", dorm.PriceMin, dorm.PriceMax, dorm.PricesCheckedOn)
		}
		if len(dorm.UniversityIDs) != 1 || dorm.UniversityIDs[0] != e.university {
			t.Errorf("universityIds = %v", dorm.UniversityIDs)
		}
		if dorm.GoogleMapsURL == nil || *dorm.GoogleMapsURL != "https://maps.app.goo.gl/abc123" {
			t.Errorf("googleMapsUrl = %v", dorm.GoogleMapsURL)
		}
		if dorm.GoogleRating != nil || dorm.RatingCount != 0 || dorm.RatingAverage != 0 {
			t.Errorf("ratings = %v %d %v", dorm.GoogleRating, dorm.RatingCount, dorm.RatingAverage)
		}
	})

	t.Run("a dorm needs only a name", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, map[string]any{"universityIds": []string{}})
		if dorm.Address != nil || dorm.Latitude != nil || dorm.PriceMin != nil || dorm.PricesCheckedOn != nil || dorm.GoogleMapsURL != nil {
			t.Errorf("dorm = %+v", dorm)
		}
		if dorm.UniversityIDs == nil {
			t.Error("universityIds is null, want []")
		}
	})

	t.Run("a student cannot add a dorm", func(t *testing.T) {
		s := e.student(t)
		rec := e.api.Post("/housing/dorms", s.bearer, map[string]any{"name": "DS Nope", "universityIds": []string{}})
		expectError(t, rec, http.StatusForbidden, "forbidden")
	})

	t.Run("adding a dorm without a session is 401", func(t *testing.T) {
		rec := e.api.Post("/housing/dorms", map[string]any{"name": "DS Nope", "universityIds": []string{}})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("bad details are refused with their own codes", func(t *testing.T) {
		staff := e.moderator(t)
		for _, tc := range []struct {
			name string
			body map[string]any
			code string
		}{
			{"unknown university", map[string]any{"universityIds": []string{"nowhere-" + e.university}}, "unknown_university"},
			{"link outside google maps", map[string]any{"googleMapsUrl": "https://example.com/maps/x"}, "invalid_maps_url"},
			{"plain http link", map[string]any{"googleMapsUrl": "http://maps.app.goo.gl/abc"}, "invalid_maps_url"},
			{"max price under min price", map[string]any{"priceMin": 900, "priceMax": 500, "pricesCheckedOn": "2026-10-01"}, "invalid_input"},
			{"prices without the date", map[string]any{"priceMin": 500, "priceMax": 900}, "invalid_input"},
			{"latitude without longitude", map[string]any{"latitude": 51.2}, "invalid_input"},
			{"short name", map[string]any{"name": "DS"}, "invalid_input"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				body := map[string]any{"name": "DS Test", "universityIds": []string{e.university}}
				for k, v := range tc.body {
					body[k] = v
				}
				expectError(t, e.api.Post("/housing/dorms", staff.bearer, body), http.StatusBadRequest, tc.code)
			})
		}
	})
}

func TestReplaceDorm(t *testing.T) {
	e := newTestEnv(t)

	t.Run("omitted fields are cleared", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, map[string]any{
			"address":         "Radziszewskiego 17",
			"priceMin":        550,
			"priceMax":        900,
			"pricesCheckedOn": "2026-10-01",
		})

		got := decode[Dorm](t, e.api.Put("/housing/dorms/"+dorm.ID.String(), staff.bearer, map[string]any{
			"name":          "DS Renamed",
			"universityIds": []string{},
		}), http.StatusOK)
		if got.Name != "DS Renamed" || got.Address != nil || got.PriceMin != nil || len(got.UniversityIDs) != 0 {
			t.Errorf("dorm = %+v", got)
		}
	})

	t.Run("a new google maps link drops the imported google data", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, map[string]any{"googleMapsUrl": "https://maps.app.goo.gl/old"})
		if _, err := e.pool.Exec(context.Background(),
			"UPDATE dorms SET google_rating = 4.1, google_review_count = 10, google_place_id = 'p' WHERE id = $1", dorm.ID); err != nil {
			t.Fatalf("set google data: %v", err)
		}

		body := map[string]any{"name": dorm.Name, "universityIds": []string{e.university}, "googleMapsUrl": "https://maps.app.goo.gl/old"}
		same := decode[Dorm](t, e.api.Put("/housing/dorms/"+dorm.ID.String(), staff.bearer, body), http.StatusOK)
		if same.GoogleRating == nil || *same.GoogleRating != 4.1 || same.GoogleReviewCount == nil || *same.GoogleReviewCount != 10 {
			t.Errorf("the same link dropped google data: %v %v", same.GoogleRating, same.GoogleReviewCount)
		}

		body["googleMapsUrl"] = "https://maps.app.goo.gl/new"
		changed := decode[Dorm](t, e.api.Put("/housing/dorms/"+dorm.ID.String(), staff.bearer, body), http.StatusOK)
		if changed.GoogleRating != nil || changed.GoogleReviewCount != nil {
			t.Errorf("a new link kept google data: %v %v", changed.GoogleRating, changed.GoogleReviewCount)
		}
	})

	t.Run("an unknown dorm is 404", func(t *testing.T) {
		staff := e.moderator(t)
		rec := e.api.Put("/housing/dorms/00000000-0000-0000-0000-000000000001", staff.bearer, map[string]any{"name": "DS Test", "universityIds": []string{}})
		expectError(t, rec, http.StatusNotFound, "not_found")
	})

	t.Run("a student cannot replace a dorm", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		s := e.student(t)
		rec := e.api.Put("/housing/dorms/"+dorm.ID.String(), s.bearer, map[string]any{"name": "DS Test", "universityIds": []string{}})
		expectError(t, rec, http.StatusForbidden, "forbidden")
	})
}

func TestListDorms(t *testing.T) {
	e := newTestEnv(t)

	t.Run("guests page through the dorms of a university by name", func(t *testing.T) {
		staff := e.moderator(t)
		university := e.newUniversity(t)
		c := e.dorm(t, staff, map[string]any{"name": "DS Cedr", "universityIds": []string{university}})
		a := e.dorm(t, staff, map[string]any{"name": "DS Akacja", "universityIds": []string{university, e.university}})
		b := e.dorm(t, staff, map[string]any{"name": "DS Brzoza", "universityIds": []string{university}})
		e.dorm(t, staff, map[string]any{"name": "DS Elsewhere"})

		first := decode[itemPage[Dorm]](t, e.api.Get("/housing/dorms?limit=2&universityId="+university), http.StatusOK)
		if len(first.Items) != 2 || first.Items[0].ID != a.ID || first.Items[1].ID != b.ID || first.NextCursor == nil {
			t.Fatalf("first page = %+v", first)
		}
		second := decode[itemPage[Dorm]](t, e.api.Get("/housing/dorms?limit=2&universityId="+university+"&cursor="+*first.NextCursor), http.StatusOK)
		if len(second.Items) != 1 || second.Items[0].ID != c.ID || second.NextCursor != nil {
			t.Fatalf("second page = %+v", second)
		}
	})

	t.Run("a student of another university sees the same dorm", func(t *testing.T) {
		staff := e.moderator(t)
		dorm := e.dorm(t, staff, nil)
		s := e.student(t)
		got := decode[Dorm](t, e.api.Get("/housing/dorms/"+dorm.ID.String(), s.bearer), http.StatusOK)
		if got.ID != dorm.ID {
			t.Errorf("dorm = %+v", got)
		}
	})

	t.Run("a broken cursor is 400", func(t *testing.T) {
		expectError(t, e.api.Get("/housing/dorms?cursor=!!"), http.StatusBadRequest, "invalid_cursor")
	})

	t.Run("an unknown dorm is 404", func(t *testing.T) {
		expectError(t, e.api.Get("/housing/dorms/00000000-0000-0000-0000-000000000001"), http.StatusNotFound, "not_found")
	})
}
