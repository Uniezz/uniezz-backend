package profile

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/google/uuid"
)

const ukrainianBio = "Студентка другого курсу, люблю гори та каву"

func (e *testEnv) setBio(t *testing.T, user testUser, bio string) Profile {
	t.Helper()
	return decode[Profile](t, e.api.Patch("/profile/me", user.bearer, map[string]any{"bio": bio}), http.StatusOK)
}

func (e *testEnv) bioTranslations(t *testing.T, userID uuid.UUID) map[string]string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT language, bio FROM profile_bio_translations WHERE user_id = $1", userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var lang, bio string
		if err := rows.Scan(&lang, &bio); err != nil {
			t.Fatal(err)
		}
		out[lang] = bio
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *testEnv) bioLanguage(t *testing.T, userID uuid.UUID) (*string, bool) {
	t.Helper()
	var lang *string
	var translated bool
	err := e.pool.QueryRow(context.Background(), "SELECT bio_language, bio_translated_at IS NOT NULL FROM users WHERE id = $1", userID).Scan(&lang, &translated)
	if err != nil {
		t.Fatal(err)
	}
	return lang, translated
}

func (e *testEnv) bioJobs(t *testing.T, userID uuid.UUID) int {
	t.Helper()
	var n int
	err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM jobs WHERE kind = $1 AND payload->>'userId' = $2", TranslateBioArgs{}.Kind(), userID.String()).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *testEnv) translatedBio(t *testing.T, user testUser) {
	t.Helper()
	e.setBio(t, user, ukrainianBio)
	if err := e.module.translateBio(context.Background(), TranslateBioArgs{UserID: user.id}); err != nil {
		t.Fatalf("translate: %v", err)
	}
}

func TestTranslateBio(t *testing.T) {
	ctx := context.Background()

	t.Run("setting a bio queues its translation", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.setBio(t, u, ukrainianBio)

		if n := e.bioJobs(t, u.id); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("a bio is translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.translatedBio(t, u)

		got := e.bioTranslations(t, u.id)
		if len(got) != 3 || got["pl"] != "[pl] "+ukrainianBio {
			t.Errorf("translations = %v", got)
		}
		if _, ok := got["uk"]; ok {
			t.Error("the source language was translated")
		}
		lang, translated := e.bioLanguage(t, u.id)
		if lang == nil || *lang != "uk" || !translated {
			t.Errorf("language = %v, translated = %v", lang, translated)
		}
	})

	t.Run("a retry does not pay again for languages already stored", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.setBio(t, u, ukrainianBio)

		e.words.failOn = translate.English
		if err := e.module.translateBio(ctx, TranslateBioArgs{UserID: u.id}); err == nil {
			t.Fatal("translate: want an error while google is down")
		}
		if _, translated := e.bioLanguage(t, u.id); translated {
			t.Error("a failed bio was marked translated")
		}

		e.words.failOn = ""
		e.words.calls = nil
		if err := e.module.translateBio(ctx, TranslateBioArgs{UserID: u.id}); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := e.words.targets(); slices.Contains(got, translate.Polish) {
			t.Errorf("retry translated %v, pl was already stored", got)
		}
		if got := e.bioTranslations(t, u.id); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("a translation of an old bio is not stored after an edit", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.setBio(t, u, ukrainianBio)

		stored, err := e.module.translations.saveBio(ctx, u.id, "old bio", "pl", "x")
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		if stored || len(e.bioTranslations(t, u.id)) != 0 {
			t.Error("a translation of a bio the student no longer has was stored")
		}
	})

	t.Run("changing the bio drops translations and queues a new one", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.translatedBio(t, u)

		e.setBio(t, u, "Студентка третього курсу, люблю море")

		if got := e.bioTranslations(t, u.id); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if _, translated := e.bioLanguage(t, u.id); translated {
			t.Error("a changed bio is still marked translated")
		}
		if n := e.bioJobs(t, u.id); n != 2 {
			t.Errorf("jobs = %d, want 2", n)
		}
	})

	t.Run("sending the same bio again keeps translations", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.translatedBio(t, u)

		e.setBio(t, u, ukrainianBio)

		if got := e.bioTranslations(t, u.id); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
		if n := e.bioJobs(t, u.id); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("changing other fields keeps translations", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.translatedBio(t, u)

		decode[Profile](t, e.api.Patch("/profile/me", u.bearer, map[string]any{"interests": []string{"climbing"}}), http.StatusOK)

		if got := e.bioTranslations(t, u.id); len(got) != 3 {
			t.Errorf("translations = %v, want 3", got)
		}
	})

	t.Run("clearing the bio drops translations and queues nothing", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)
		e.translatedBio(t, u)

		e.setBio(t, u, "")

		if got := e.bioTranslations(t, u.id); len(got) != 0 {
			t.Errorf("translations = %v, want none", got)
		}
		if n := e.bioJobs(t, u.id); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
	})

	t.Run("an empty bio needs no translation", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.otpUser(t)

		if err := e.module.translateBio(ctx, TranslateBioArgs{UserID: u.id}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for an empty bio")
		}
	})

	t.Run("a missing student needs no translation", func(t *testing.T) {
		e := newTestEnv(t)
		if err := e.module.translateBio(ctx, TranslateBioArgs{UserID: uuid.New()}); err != nil {
			t.Errorf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a missing student")
		}
	})
}

func TestTranslatePending(t *testing.T) {
	t.Run("only old bios not translated yet are queued", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		old, fresh, done, empty := e.otpUser(t), e.otpUser(t), e.otpUser(t), e.otpUser(t)
		for _, u := range []testUser{old, fresh, done} {
			e.setBio(t, u, ukrainianBio)
		}
		ids := []uuid.UUID{old.id, fresh.id, done.id, empty.id}
		if _, err := e.pool.Exec(ctx, "DELETE FROM jobs WHERE kind = $1 AND payload->>'userId' IN (SELECT unnest($2::uuid[])::text)", TranslateBioArgs{}.Kind(), ids); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE users SET created_at = '2000-01-01' WHERE id = ANY($1)", []uuid.UUID{old.id, done.id, empty.id}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE users SET bio_translated_at = NOW() WHERE id = $1", done.id); err != nil {
			t.Fatal(err)
		}

		if err := e.module.translatePending(ctx, TranslatePendingArgs{}); err != nil {
			t.Fatalf("pending: %v", err)
		}

		for _, tc := range []struct {
			name string
			id   uuid.UUID
			want int
		}{
			{"old", old.id, 1},
			{"fresh", fresh.id, 0},
			{"translated", done.id, 0},
			{"empty", empty.id, 0},
		} {
			if n := e.bioJobs(t, tc.id); n != tc.want {
				t.Errorf("%s bio jobs = %d, want %d", tc.name, n, tc.want)
			}
		}
	})
}
