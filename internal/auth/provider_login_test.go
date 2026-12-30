package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

func TestLogins_SignInWithProvider(t *testing.T) {
	pool := setupTestDB(t)
	db := database.New(pool)
	ctx := context.Background()
	p := newTestProvider(t)
	l := newLogins(db, NewUserRepository(db), NewSessionRepository(db), newLoginCodeRepository(db), newUniversityRepository(db), time.Hour)
	l.identities = newIdentityRepository(db)
	l.providers = p.verifier()

	signIn := func(t *testing.T, subject string) uuid.UUID {
		t.Helper()
		userID, err := l.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: p.token(t, googleClaims(subject), "k1"), UniversityID: uniKUL})
		if err != nil {
			t.Fatalf("signInWithProvider failed: %v", err)
		}
		deleteUserOnCleanup(t, pool, userID)
		return userID
	}

	t.Run("the first sign-in creates an unverified account with the google names", func(t *testing.T) {
		userID := signIn(t, uuid.NewString())

		var verified bool
		var first, last *string
		if err := pool.QueryRow(ctx, "SELECT verified_at IS NOT NULL, first_name, last_name FROM users WHERE id = $1", userID).Scan(&verified, &first, &last); err != nil {
			t.Fatalf("read user: %v", err)
		}
		if verified {
			t.Error("expected a new google account to be unverified")
		}
		if first == nil || *first != "Jan" || last == nil || *last != "Kowalski" {
			t.Errorf("expected names Jan Kowalski, got %v %v", first, last)
		}
	})

	t.Run("a google name in Cyrillic is saved in Latin letters", func(t *testing.T) {
		claims := googleClaims(uuid.NewString())
		claims.GivenName, claims.FamilyName = "Юрій", "Щербак"
		userID, err := l.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: p.token(t, claims, "k1"), UniversityID: uniKUL})
		if err != nil {
			t.Fatalf("signInWithProvider failed: %v", err)
		}
		deleteUserOnCleanup(t, pool, userID)

		var first, last string
		if err := pool.QueryRow(ctx, "SELECT first_name, last_name FROM users WHERE id = $1", userID).Scan(&first, &last); err != nil {
			t.Fatalf("read user: %v", err)
		}
		if first != "Iurii" || last != "Shcherbak" {
			t.Errorf("expected Iurii Shcherbak, got %q %q", first, last)
		}
	})

	t.Run("signing in again returns the same account", func(t *testing.T) {
		subject := uuid.NewString()

		if first, second := signIn(t, subject), signIn(t, subject); first != second {
			t.Errorf("expected the same account, got %s and %s", first, second)
		}
	})

	t.Run("signing in after deleting the account creates a new one", func(t *testing.T) {
		subject := uuid.NewString()
		first := signIn(t, subject)
		if _, err := pool.Exec(ctx, "UPDATE users SET deleted_at = NOW() WHERE id = $1", first); err != nil {
			t.Fatalf("delete user: %v", err)
		}

		if second := signIn(t, subject); second == first {
			t.Error("expected a new account after deletion")
		}
	})

	t.Run("an unknown university is rejected", func(t *testing.T) {
		_, err := l.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: p.token(t, googleClaims(uuid.NewString()), "k1"), UniversityID: "nope"})
		if !errors.Is(err, ErrUnknownUniversity) {
			t.Errorf("expected ErrUnknownUniversity, got %v", err)
		}
	})

	t.Run("an existing account signs in without a university", func(t *testing.T) {
		subject := uuid.NewString()
		first := signIn(t, subject)

		second, err := l.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: p.token(t, googleClaims(subject), "k1")})
		if err != nil {
			t.Fatalf("signInWithProvider failed: %v", err)
		}
		if second != first {
			t.Errorf("expected the same account, got %s and %s", first, second)
		}
	})

	t.Run("a new account without a university is university_required and nothing is created, so the same token can retry", func(t *testing.T) {
		subject := uuid.NewString()
		token := p.token(t, googleClaims(subject), "k1")

		_, err := l.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: token})
		if !errors.Is(err, ErrUniversityRequired) {
			t.Fatalf("expected ErrUniversityRequired, got %v", err)
		}
		if status, code := errorResponses.Lookup(err); status != http.StatusBadRequest || code != "university_required" {
			t.Errorf("expected 400 university_required, got %d %q", status, code)
		}
		var n int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM user_identities WHERE provider = $1 AND subject = $2", ProviderGoogle, subject).Scan(&n); err != nil {
			t.Fatalf("count identities: %v", err)
		}
		if n != 0 {
			t.Errorf("expected no identity, got %d", n)
		}

		userID, err := l.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: token, UniversityID: uniKUL})
		if err != nil {
			t.Fatalf("retry failed: %v", err)
		}
		deleteUserOnCleanup(t, pool, userID)
	})

	t.Run("an apple code is not spent on university_required and is exchanged on the retry", func(t *testing.T) {
		var mu sync.Mutex
		spent := map[string]bool{}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			code := r.FormValue("code")
			if spent[code] {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			spent[code] = true
			_, _ = w.Write([]byte(`{"refresh_token":"rt-` + code + `"}`))
		}))
		t.Cleanup(srv.Close)
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		l.apple = &appleClient{baseURL: srv.URL, clientID: "com.uniezz", teamID: "team", keyID: "key", key: key, http: srv.Client()}
		t.Cleanup(func() { l.apple = nil })

		subject := uuid.NewString()
		in := providerSignIn{Provider: ProviderApple, IDToken: p.token(t, appleClaims(subject), "k1"), AuthorizationCode: "code-" + subject}
		if _, err := l.signInWithProvider(ctx, in); !errors.Is(err, ErrUniversityRequired) {
			t.Fatalf("expected ErrUniversityRequired, got %v", err)
		}
		in.UniversityID = uniKUL
		userID, err := l.signInWithProvider(ctx, in)
		if err != nil {
			t.Fatalf("retry failed: %v", err)
		}
		deleteUserOnCleanup(t, pool, userID)

		var refreshToken *string
		if err := pool.QueryRow(ctx, "SELECT apple_refresh_token FROM user_identities WHERE provider = $1 AND subject = $2", ProviderApple, subject).Scan(&refreshToken); err != nil {
			t.Fatalf("read identity: %v", err)
		}
		if refreshToken == nil || *refreshToken != "rt-code-"+subject {
			t.Errorf("refresh token = %v, want rt-code-%s", refreshToken, subject)
		}
	})

	t.Run("two first sign-ins at once end with one account", func(t *testing.T) {
		subject := uuid.NewString()
		token := p.token(t, googleClaims(subject), "k1")
		ids := make(chan uuid.UUID, 2)
		errs := make(chan error, 2)
		for range 2 {
			go func() {
				id, err := l.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: token, UniversityID: uniKUL})
				ids <- id
				errs <- err
			}()
		}
		a, b := <-ids, <-ids
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatalf("signInWithProvider failed: %v", err)
			}
		}
		deleteUserOnCleanup(t, pool, a)
		deleteUserOnCleanup(t, pool, b)
		if a != b {
			t.Errorf("expected one account, got %s and %s", a, b)
		}
	})
}
