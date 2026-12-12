package auth

import (
	"context"
	"errors"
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
