package profile

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

func TestUpdateMeDetails(t *testing.T) {
	e := newTestEnv(t)
	u := e.otpUser(t)

	body := decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{
		"bio":       "<b>Hi</b>, I study CS",
		"interests": []string{"Go", "go", "climbing"},
		"privacy":   map[string]bool{"showEmail": true},
	}), http.StatusOK)

	if body.Bio == nil || *body.Bio != "Hi, I study CS" {
		t.Errorf("bio = %v, want the text without HTML", body.Bio)
	}
	if len(body.Interests) != 2 || body.Interests[0] != "Go" || body.Interests[1] != "climbing" {
		t.Errorf("interests = %v, want [Go climbing]", body.Interests)
	}
	if !body.Privacy["showEmail"] || !body.Privacy["showFaculty"] || !body.Privacy["showYear"] {
		t.Errorf("privacy = %v, want every setting true", body.Privacy)
	}

	body = decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{
		"bio":     "",
		"privacy": map[string]bool{"showYear": false},
	}), http.StatusOK)
	if body.Bio != nil {
		t.Errorf("an empty bio must clear it, got %q", *body.Bio)
	}
	if len(body.Interests) != 2 {
		t.Errorf("interests must stay when not sent, got %v", body.Interests)
	}
	if !body.Privacy["showEmail"] || body.Privacy["showYear"] {
		t.Errorf("privacy must merge, got %v", body.Privacy)
	}

	if rec := e.api.Patch("/profile/me", u.bearer, map[string]any{"privacy": map[string]bool{"showShoeSize": true}}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown privacy setting: expected 400, got %d", rec.Code)
	}
	expectError(t, e.api.Patch("/profile/me", u.bearer, map[string]any{"interests": []string{"   "}}), http.StatusBadRequest, "invalid_input")
}

func TestGetProfile(t *testing.T) {
	e := newTestEnv(t)
	viewer := e.otpUser(t)
	student := e.newUser(t, "umcs", "public-"+uuid.NewString()+"@umcs.pl")
	ctx := context.Background()

	_, err := e.pool.Exec(ctx, `
		INSERT INTO student_programmes (user_id, faculty_name, programme_name, year_of_study, is_primary)
		VALUES ($1, 'WMFiI', 'Informatyka', 2, TRUE)`, student.id)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("hides the email by default and shows faculty and year", func(t *testing.T) {
		p := decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)
		if p.Email != nil {
			t.Errorf("email must be hidden by default, got %q", *p.Email)
		}
		if len(p.Programmes) != 1 || p.Programmes[0].Faculty == nil || p.Programmes[0].YearOfStudy == nil {
			t.Errorf("programmes = %+v, want faculty and year shown", p.Programmes)
		}
	})

	t.Run("follows the student's privacy settings", func(t *testing.T) {
		decode[Profile](t, e.api.Patch("/profile/me", student.bearer, map[string]any{
			"privacy": map[string]bool{"showEmail": true, "showFaculty": false, "showYear": false},
		}), http.StatusOK)

		p := decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)
		if p.Email == nil {
			t.Error("email must be shown")
		}
		if p.Programmes[0].Faculty != nil || p.Programmes[0].YearOfStudy != nil {
			t.Errorf("programmes = %+v, want faculty and year hidden", p.Programmes)
		}
		if p.Programmes[0].Programme != "Informatyka" {
			t.Errorf("programme name must stay, got %q", p.Programmes[0].Programme)
		}
	})

	t.Run("shows the student's banner", func(t *testing.T) {
		banner := insertMediaOf(ctx, e.pool, student.id, media.KindBanner, "pending")
		decode[Profile](t, e.api.Patch("/profile/me", student.bearer, map[string]any{"bannerMediaId": banner.String()}), http.StatusOK)

		p := decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)
		if p.BannerURL == nil || *p.BannerURL != bannerURL(banner) {
			t.Errorf("bannerUrl = %v, want %s", p.BannerURL, bannerURL(banner))
		}
	})

	t.Run("shows staff roles on the profile and in lists, but search does not match them", func(t *testing.T) {
		staff := e.newUser(t, "umcs", "staff-"+uuid.NewString()+"@umcs.pl")
		if _, err := e.pool.Exec(ctx, "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", staff.id, auth.RoleAdmin); err != nil {
			t.Fatal(err)
		}
		tag := "staff" + uuid.NewString()[:8]
		if _, err := e.pool.Exec(ctx, "UPDATE users SET last_name = $2 WHERE id = ANY($1)", []uuid.UUID{staff.id, student.id}, tag); err != nil {
			t.Fatal(err)
		}

		got := decode[PublicProfile](t, e.api.Get("/profiles/"+staff.id.String(), viewer.bearer), http.StatusOK)
		if !slices.Equal(got.Roles, []auth.Role{auth.RoleAdmin}) {
			t.Errorf("staff roles = %v", got.Roles)
		}
		plain := decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)
		if plain.Roles == nil || len(plain.Roles) != 0 {
			t.Errorf("student roles = %#v, want []", plain.Roles)
		}

		type page struct{ Items []ProfileSummary }
		list := decode[page](t, e.api.Get("/profiles?q="+tag, viewer.bearer), http.StatusOK)
		roles := map[uuid.UUID][]auth.Role{}
		for _, item := range list.Items {
			roles[item.ID] = item.Roles
		}
		if len(roles) != 2 || len(roles[staff.id]) != 1 || roles[student.id] == nil || len(roles[student.id]) != 0 {
			t.Errorf("summary roles = %v", roles)
		}
		search := decode[page](t, e.api.Get("/profiles?q="+tag+"+moderator", viewer.bearer), http.StatusOK)
		if len(search.Items) != 0 {
			t.Errorf("searching a role matched %d students", len(search.Items))
		}
	})

	t.Run("shows the name of a role an admin created on the profile and in lists", func(t *testing.T) {
		staff := e.newUser(t, "umcs", "staff-"+uuid.NewString()+"@umcs.pl")
		ctx := context.Background()
		key, name := "editor-"+uuid.NewString()[:8], "FAQ editor "+uuid.NewString()[:8]
		if _, err := e.pool.Exec(ctx, `WITH r AS (INSERT INTO roles (key, name) VALUES ($1, $2) RETURNING key)
			INSERT INTO user_roles (user_id, role) SELECT $3, key FROM r`, key, name, staff.id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = e.pool.Exec(context.Background(), "DELETE FROM user_roles WHERE role = $1", key)
			_, _ = e.pool.Exec(context.Background(), "DELETE FROM roles WHERE key = $1", key)
		})

		got := decode[PublicProfile](t, e.api.Get("/profiles/"+staff.id.String(), viewer.bearer), http.StatusOK)
		if got.RoleName == nil || *got.RoleName != name || len(got.Roles) != 0 {
			t.Errorf("roleName = %v, roles = %v, want %s and []", got.RoleName, got.Roles, name)
		}
		plain := decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)
		if plain.RoleName != nil {
			t.Errorf("student roleName = %v, want null", *plain.RoleName)
		}

		tag := "editor" + uuid.NewString()[:8]
		if _, err := e.pool.Exec(ctx, "UPDATE users SET last_name = $2 WHERE id = $1", staff.id, tag); err != nil {
			t.Fatal(err)
		}
		list := decode[struct{ Items []ProfileSummary }](t, e.api.Get("/profiles?q="+tag, viewer.bearer), http.StatusOK)
		if len(list.Items) != 1 || list.Items[0].RoleName == nil || *list.Items[0].RoleName != name {
			t.Errorf("summaries = %+v, want one with roleName %s", list.Items, name)
		}
	})

	t.Run("unknown student is 404, no session is 401", func(t *testing.T) {
		expectError(t, e.api.Get("/profiles/"+uuid.NewString(), viewer.bearer), http.StatusNotFound, "not_found")
		if rec := e.api.Get("/profiles/" + student.id.String()); rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("a student being deleted is 404", func(t *testing.T) {
		deleted := e.newUser(t, "umcs", "deleted-"+uuid.NewString()+"@umcs.pl")
		if _, err := e.pool.Exec(ctx, "UPDATE users SET deleted_at = NOW() WHERE id = $1", deleted.id); err != nil {
			t.Fatal(err)
		}

		expectError(t, e.api.Get("/profiles/"+deleted.id.String(), viewer.bearer), http.StatusNotFound, "not_found")
	})
}

func TestPublicProfileAgeDoesNotExposeBirthDate(t *testing.T) {
	e := newTestEnv(t)
	viewer := e.otpUser(t)
	student := e.otpUser(t)

	birthDate := "2006-02-28"
	decode[Profile](t, e.api.Patch("/profile/me", student.bearer, map[string]any{
		"birthDate": birthDate,
	}), http.StatusOK)

	public := decode[map[string]any](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)

	if _, exists := public["birthDate"]; exists {
		t.Fatal("public profile must not expose birthDate")
	}
	if age, ok := public["age"].(float64); !ok || age != 20 {
		t.Errorf("age = %v, want 20", public["age"])
	}
}

func TestPublicProfilePhotosVisibleToEveryone(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	viewer := e.otpUser(t)
	student := e.otpUser(t)

	avatar := insertMedia(ctx, e.pool, student.id, "pending")
	first := insertMedia(ctx, e.pool, student.id, "pending")
	second := insertMedia(ctx, e.pool, student.id, "pending")

	decode[Profile](t, e.api.Patch("/profile/me", student.bearer, map[string]any{
		"avatarMediaId": avatar.String(),
	}), http.StatusOK)
	for _, photo := range []uuid.UUID{first, second} {
		rec := e.api.Post("/profile/photos", student.bearer, map[string]any{
			"mediaId": photo.String(),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("adding photo: expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	getPhotos := func() []any {
		profile := decode[map[string]any](t,
			e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK)
		photos, ok := profile["photos"].([]any)
		if !ok {
			t.Fatalf("photos = %T, want array", profile["photos"])
		}
		return photos
	}

	photos := getPhotos()
	if len(photos) != 3 {
		t.Fatalf("unconnected viewer got %d photos, want 3: %v", len(photos), photos)
	}
	for i, want := range []string{avatarURL(avatar), avatarURL(first), avatarURL(second)} {
		if photos[i] != want {
			t.Errorf("photos[%d] = %v, want %s", i, photos[i], want)
		}
	}
}

func TestListProfiles(t *testing.T) {
	e := newTestEnv(t)
	viewer := e.otpUser(t)
	ctx := context.Background()
	tag := "list" + uuid.NewString()[:8]

	var ids []uuid.UUID
	for i := range 5 {
		u := e.newUser(t, "umcs", "list-"+uuid.NewString()+"@umcs.pl")
		_, err := e.pool.Exec(ctx, "UPDATE users SET last_name = $2, created_at = NOW() - make_interval(mins => $3) WHERE id = $1", u.id, tag, i)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.id)
	}
	other := e.newUser(t, "kul", "list-"+uuid.NewString()+"@student.kul.pl")
	if _, err := e.pool.Exec(ctx, "UPDATE users SET last_name = $2 WHERE id = $1", other.id, tag); err != nil {
		t.Fatal(err)
	}

	type page struct {
		Items      []ProfileSummary `json:"items"`
		NextCursor *string          `json:"nextCursor"`
	}
	list := func(t *testing.T, params url.Values) page {
		t.Helper()
		return decode[page](t, e.api.Get("/profiles?"+params.Encode(), viewer.bearer), http.StatusOK)
	}

	t.Run("walks every page newest first without gaps or repeats", func(t *testing.T) {
		var got []uuid.UUID
		params := url.Values{"q": {tag}, "university": {"umcs"}, "limit": {"2"}}
		for range 10 {
			p := list(t, params)
			for _, item := range p.Items {
				got = append(got, item.ID)
			}
			if p.NextCursor == nil {
				break
			}
			params.Set("cursor", *p.NextCursor)
		}

		if len(got) != len(ids) {
			t.Fatalf("got %d profiles, want %d", len(got), len(ids))
		}
		for i := range ids {
			if got[i] != ids[i] {
				t.Errorf("position %d: got %v, want %v", i, got[i], ids[i])
			}
		}
	})

	t.Run("filters by university and name, treating LIKE wildcards literally", func(t *testing.T) {
		if p := list(t, url.Values{"q": {tag}}); len(p.Items) != 6 {
			t.Errorf("expected 6 profiles across universities, got %d", len(p.Items))
		}
		if p := list(t, url.Values{"q": {tag}, "university": {"kul"}}); len(p.Items) != 1 || p.Items[0].ID != other.id {
			t.Errorf("expected only the KUL profile, got %+v", p.Items)
		}
		if p := list(t, url.Values{"q": {tag + "%"}}); len(p.Items) != 0 {
			t.Errorf("%% must not act as a wildcard, got %d profiles", len(p.Items))
		}
	})

	t.Run("returns the avatar URL of ready avatars only", func(t *testing.T) {
		avatars := map[uuid.UUID]uuid.UUID{}
		for i, status := range []string{"ready", "deleting"} {
			mediaID := insertMedia(ctx, e.pool, ids[i], status)
			if _, err := e.pool.Exec(ctx, "UPDATE users SET avatar_media_id = $2 WHERE id = $1", ids[i], mediaID); err != nil {
				t.Fatal(err)
			}
			avatars[ids[i]] = mediaID
		}

		p := list(t, url.Values{"q": {tag}, "university": {"umcs"}})
		for _, item := range p.Items {
			switch item.ID {
			case ids[0]:
				if item.AvatarURL == nil || *item.AvatarURL != avatarURL(avatars[ids[0]]) {
					t.Errorf("ready avatar: got %v, want %s", item.AvatarURL, avatarURL(avatars[ids[0]]))
				}
			default:
				if item.AvatarURL != nil {
					t.Errorf("profile %v: expected no avatar URL, got %s", item.ID, *item.AvatarURL)
				}
			}
		}
	})

	t.Run("rejects a malformed cursor", func(t *testing.T) {
		expectError(t, e.api.Get("/profiles?cursor=not-a-cursor", viewer.bearer), http.StatusBadRequest, "invalid_cursor")
	})

	t.Run("leaves out students being deleted", func(t *testing.T) {
		deleted := e.newUser(t, "umcs", "list-"+uuid.NewString()+"@umcs.pl")
		if _, err := e.pool.Exec(ctx, "UPDATE users SET last_name = $2, deleted_at = NOW() WHERE id = $1", deleted.id, tag); err != nil {
			t.Fatal(err)
		}

		p := list(t, url.Values{"q": {tag}, "university": {"umcs"}})
		for _, item := range p.Items {
			if item.ID == deleted.id {
				t.Errorf("profile %v is being deleted and must not be listed", deleted.id)
			}
		}
		if len(p.Items) != len(ids) {
			t.Errorf("got %d profiles, want %d", len(p.Items), len(ids))
		}
	})

	t.Run("leaves out students without a first or last name", func(t *testing.T) {
		nameless := tag + "x"
		var hidden []uuid.UUID
		for _, set := range []string{"first_name = NULL, last_name = $2", "first_name = $2, last_name = NULL"} {
			u := e.newUser(t, "umcs", "list-"+uuid.NewString()+"@umcs.pl")
			if _, err := e.pool.Exec(ctx, "UPDATE users SET "+set+" WHERE id = $1", u.id, nameless); err != nil {
				t.Fatal(err)
			}
			hidden = append(hidden, u.id)
		}
		named := e.newUser(t, "umcs", "list-"+uuid.NewString()+"@umcs.pl")
		if _, err := e.pool.Exec(ctx, "UPDATE users SET last_name = $2 WHERE id = $1", named.id, nameless); err != nil {
			t.Fatal(err)
		}

		p := list(t, url.Values{"q": {nameless}})
		if len(p.Items) != 1 || p.Items[0].ID != named.id {
			t.Errorf("got %+v, want only %v (hidden: %v)", p.Items, named.id, hidden)
		}
	})
}
