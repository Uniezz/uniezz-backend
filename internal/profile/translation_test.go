package profile

import (
	"context"
	"net/http"
	"testing"
)

func (e *testEnv) speaks(t *testing.T, user testUser, language string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET language = $2 WHERE id = $1", user.id, language); err != nil {
		t.Fatal(err)
	}
}

func TestReadTranslatedBio(t *testing.T) {
	cases := []struct {
		name     string
		language string
		prefix   string
	}{
		{"a polish reader gets the polish translation", "pl", "[pl] "},
		{"an english reader gets the english translation", "en", "[en] "},
		{"a belarusian reader gets the russian translation", "be", "[ru] "},
		{"a german reader gets the english translation", "de", "[en] "},
		{"a ukrainian reader gets the original", "uk", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			author := e.otpUser(t)
			e.translatedBio(t, author)
			reader := e.otpUser(t)
			e.speaks(t, reader, tc.language)

			got := decode[PublicProfile](t, e.api.Get("/profiles/"+author.id.String(), reader.bearer), http.StatusOK)
			if got.Bio == nil || *got.Bio != tc.prefix+ukrainianBio {
				t.Errorf("bio = %v, want %q", got.Bio, tc.prefix+ukrainianBio)
			}
		})
	}

	t.Run("a bio not translated yet comes as written", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.otpUser(t)
		e.setBio(t, author, ukrainianBio)
		reader := e.otpUser(t)
		e.speaks(t, reader, "en")

		got := decode[PublicProfile](t, e.api.Get("/profiles/"+author.id.String(), reader.bearer), http.StatusOK)
		if got.Bio == nil || *got.Bio != ukrainianBio {
			t.Errorf("bio = %v, want the original", got.Bio)
		}
	})

	t.Run("the student always gets their own original", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.otpUser(t)
		e.translatedBio(t, author)
		e.speaks(t, author, "en")

		public := decode[PublicProfile](t, e.api.Get("/profiles/"+author.id.String(), author.bearer), http.StatusOK)
		if public.Bio == nil || *public.Bio != ukrainianBio {
			t.Errorf("public bio = %v, want the original", public.Bio)
		}
		me := decode[Profile](t, e.api.Get("/profile/me", author.bearer), http.StatusOK)
		if me.Bio == nil || *me.Bio != ukrainianBio {
			t.Errorf("own bio = %v, want the original", me.Bio)
		}
		updated := e.setBio(t, author, ukrainianBio)
		if updated.Bio == nil || *updated.Bio != ukrainianBio {
			t.Errorf("updated bio = %v, want the original", updated.Bio)
		}
	})

	t.Run("a cleared bio stays null for every reader", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.otpUser(t)
		e.translatedBio(t, author)
		e.setBio(t, author, "")
		reader := e.otpUser(t)
		e.speaks(t, reader, "en")

		got := decode[PublicProfile](t, e.api.Get("/profiles/"+author.id.String(), reader.bearer), http.StatusOK)
		if got.Bio != nil {
			t.Errorf("bio = %q, want null", *got.Bio)
		}
	})
}
