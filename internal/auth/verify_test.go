package auth

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeAccounts struct {
	pool    *pgxpool.Pool
	deleted []uuid.UUID
}

func (f *fakeAccounts) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	f.deleted = append(f.deleted, userID)
	_, err := database.New(f.pool).Conn(ctx).Exec(ctx, "UPDATE users SET deleted_at = NOW() WHERE id = $1", userID)
	return err
}

type verifyEnv struct {
	pool     *pgxpool.Pool
	provider *testProvider
	logins   *logins
	accounts *fakeAccounts
	module   Module
}

func newVerifyEnv(t *testing.T) *verifyEnv {
	t.Helper()
	pool := setupTestDB(t)
	db := database.New(pool)
	p := newTestProvider(t)
	accounts := &fakeAccounts{pool: pool}
	l := newLogins(db, NewUserRepository(db), NewSessionRepository(db), newLoginCodeRepository(db), newUniversityRepository(db), time.Hour)
	l.identities = newIdentityRepository(db)
	l.providers = p.verifier()
	l.accounts = accounts
	l.usosLinks = newUsosLinkRepository(db)
	return &verifyEnv{pool: pool, provider: p, logins: l, accounts: accounts, module: Module{tx: db, logins: l}}
}

func (e *verifyEnv) googleUser(t *testing.T, subject string) uuid.UUID {
	t.Helper()
	userID, err := e.logins.signInWithProvider(context.Background(), providerSignIn{Provider: ProviderGoogle, IDToken: e.provider.token(t, googleClaims(subject), "k1"), UniversityID: uniKUL})
	if err != nil {
		t.Fatalf("signInWithProvider failed: %v", err)
	}
	deleteUserOnCleanup(t, e.pool, userID)
	return userID
}

func (e *verifyEnv) verifiedBy(t *testing.T, userID uuid.UUID) *string {
	t.Helper()
	var by *string
	if err := e.pool.QueryRow(context.Background(), "SELECT verified_by FROM users WHERE id = $1", userID).Scan(&by); err != nil {
		t.Fatalf("read verified_by: %v", err)
	}
	return by
}

func kulEmail() string { return "verify-" + uuid.NewString() + "@student.kul.pl" }

func TestLogins_Attach(t *testing.T) {
	ctx := context.Background()

	t.Run("an email login verifies an unverified account and can then log in to it", func(t *testing.T) {
		e := newVerifyEnv(t)
		userID := e.googleUser(t, uuid.NewString())
		email := kulEmail()

		if err := e.logins.attach(ctx, userID, Identity{UniversityID: uniKUL, Email: email}, VerifiedByEmail); err != nil {
			t.Fatalf("attach failed: %v", err)
		}

		if by := e.verifiedBy(t, userID); by == nil || *by != string(VerifiedByEmail) {
			t.Errorf("expected verified by email, got %v", by)
		}
		u, err := e.logins.signIn(ctx, Identity{UniversityID: uniKUL, Email: email})
		if err != nil {
			t.Fatalf("signIn failed: %v", err)
		}
		if u.ID != userID {
			t.Errorf("expected the email to log in to %s, got %s", userID, u.ID)
		}
	})

	t.Run("a USOS login brings its programmes into the profile", func(t *testing.T) {
		e := newVerifyEnv(t)
		profiles := &recordingProfiles{db: database.New(e.pool)}
		e.logins.profiles = profiles
		userID := e.googleUser(t, uuid.NewString())
		initial := InitialProfile{Programmes: []InitialProgramme{{Programme: "Informatyka", IsPrimary: true}}}

		if err := e.logins.attach(ctx, userID, Identity{UniversityID: uniUMCS, UsosUserID: testUsosUserID(), Profile: initial}, VerifiedByUsos); err != nil {
			t.Fatalf("attach failed: %v", err)
		}
		if len(profiles.initialProfiles) != 1 || len(profiles.initialProfiles[0].Programmes) != 1 {
			t.Errorf("expected the USOS programmes passed to InitProfile, got %+v", profiles.initialProfiles)
		}
	})

	t.Run("verifying does not restore names the student cleared", func(t *testing.T) {
		e := newVerifyEnv(t)
		userID := e.googleUser(t, uuid.NewString())
		if _, err := e.pool.Exec(ctx, "UPDATE users SET first_name = NULL, last_name = NULL, profile_names_customized = TRUE WHERE id = $1", userID); err != nil {
			t.Fatal(err)
		}

		if err := e.logins.attach(ctx, userID, Identity{UniversityID: uniUMCS, UsosUserID: testUsosUserID(), FirstName: "Jan", LastName: "Kowalski"}, VerifiedByUsos); err != nil {
			t.Fatalf("attach failed: %v", err)
		}
		var first, last *string
		if err := e.pool.QueryRow(ctx, "SELECT first_name, last_name FROM users WHERE id = $1", userID).Scan(&first, &last); err != nil {
			t.Fatal(err)
		}
		if first != nil || last != nil {
			t.Errorf("names = %v %v, want both null", first, last)
		}
	})

	t.Run("an email of another student is 409 already_registered", func(t *testing.T) {
		e := newVerifyEnv(t)
		email := kulEmail()
		other, err := e.logins.signIn(ctx, Identity{UniversityID: uniKUL, Email: email})
		if err != nil {
			t.Fatalf("signIn failed: %v", err)
		}
		deleteUserOnCleanup(t, e.pool, other.ID)
		userID := e.googleUser(t, uuid.NewString())

		err = e.logins.attach(ctx, userID, Identity{UniversityID: uniKUL, Email: email}, VerifiedByEmail)
		if !errors.Is(err, ErrAlreadyRegistered) {
			t.Fatalf("expected ErrAlreadyRegistered, got %v", err)
		}
		if by := e.verifiedBy(t, userID); by != nil {
			t.Errorf("expected the account to stay unverified, got %v", *by)
		}
	})

	t.Run("verifying an account that is already verified changes nothing", func(t *testing.T) {
		e := newVerifyEnv(t)
		u, err := e.logins.signIn(ctx, Identity{UniversityID: uniKUL, Email: kulEmail()})
		if err != nil {
			t.Fatalf("signIn failed: %v", err)
		}
		deleteUserOnCleanup(t, e.pool, u.ID)

		if err := e.logins.attach(ctx, u.ID, Identity{UniversityID: uniKUL, Email: kulEmail()}, VerifiedByEmail); err != nil {
			t.Fatalf("attach failed: %v", err)
		}
		var email string
		if err := e.pool.QueryRow(ctx, "SELECT email FROM users WHERE id = $1", u.ID).Scan(&email); err != nil {
			t.Fatalf("read email: %v", err)
		}
		if email != *u.Email {
			t.Errorf("expected the email to stay %q, got %q", *u.Email, email)
		}
	})
}

func TestModule_Verify(t *testing.T) {
	ctx := context.Background()

	t.Run("a document verifies the student and a revoke takes it back", func(t *testing.T) {
		e := newVerifyEnv(t)
		userID := e.googleUser(t, uuid.NewString())

		if err := e.module.Verify(ctx, userID); err != nil {
			t.Fatalf("Verify failed: %v", err)
		}
		if by := e.verifiedBy(t, userID); by == nil || *by != string(VerifiedByDocument) {
			t.Fatalf("expected verified by document, got %v", by)
		}
		if err := e.module.RevokeVerification(ctx, userID); err != nil {
			t.Fatalf("RevokeVerification failed: %v", err)
		}
		if by := e.verifiedBy(t, userID); by != nil {
			t.Errorf("expected unverified after revoke, got %v", *by)
		}
	})

	t.Run("a student verified through their university cannot be revoked", func(t *testing.T) {
		e := newVerifyEnv(t)
		u, err := e.logins.signIn(ctx, Identity{UniversityID: uniKUL, Email: kulEmail()})
		if err != nil {
			t.Fatalf("signIn failed: %v", err)
		}
		deleteUserOnCleanup(t, e.pool, u.ID)

		if err := e.module.RevokeVerification(ctx, u.ID); !errors.Is(err, ErrVerifiedByUniversity) {
			t.Errorf("expected ErrVerifiedByUniversity, got %v", err)
		}
	})

	t.Run("verifying an unknown student is ErrUserNotFound", func(t *testing.T) {
		e := newVerifyEnv(t)

		if err := e.module.Verify(ctx, uuid.New()); !errors.Is(err, ErrUserNotFound) {
			t.Errorf("expected ErrUserNotFound, got %v", err)
		}
	})
}

func TestLogins_LinkProvider(t *testing.T) {
	ctx := context.Background()

	verifiedUser := func(t *testing.T, e *verifyEnv) uuid.UUID {
		t.Helper()
		u, err := e.logins.signIn(ctx, Identity{UniversityID: uniKUL, Email: kulEmail()})
		if err != nil {
			t.Fatalf("signIn failed: %v", err)
		}
		deleteUserOnCleanup(t, e.pool, u.ID)
		return u.ID
	}

	t.Run("a google account of an unverified account moves and that account is deleted", func(t *testing.T) {
		e := newVerifyEnv(t)
		subject := uuid.NewString()
		empty := e.googleUser(t, subject)
		userID := verifiedUser(t, e)

		if err := e.logins.linkProvider(ctx, userID, providerSignIn{Provider: ProviderGoogle, IDToken: e.provider.token(t, googleClaims(subject), "k1")}); err != nil {
			t.Fatalf("linkProvider failed: %v", err)
		}

		if len(e.accounts.deleted) != 1 || e.accounts.deleted[0] != empty {
			t.Errorf("expected %s to be deleted, got %v", empty, e.accounts.deleted)
		}
		got, err := e.logins.signInWithProvider(ctx, providerSignIn{Provider: ProviderGoogle, IDToken: e.provider.token(t, googleClaims(subject), "k1"), UniversityID: uniKUL})
		if err != nil {
			t.Fatalf("signInWithProvider failed: %v", err)
		}
		if got != userID {
			t.Errorf("expected google to log in to %s, got %s", userID, got)
		}
	})

	t.Run("a google account of a verified account is 409 identity_taken", func(t *testing.T) {
		e := newVerifyEnv(t)
		subject := uuid.NewString()
		owner := verifiedUser(t, e)
		if err := e.logins.linkProvider(ctx, owner, providerSignIn{Provider: ProviderGoogle, IDToken: e.provider.token(t, googleClaims(subject), "k1")}); err != nil {
			t.Fatalf("linkProvider failed: %v", err)
		}

		err := e.logins.linkProvider(ctx, verifiedUser(t, e), providerSignIn{Provider: ProviderGoogle, IDToken: e.provider.token(t, googleClaims(subject), "k1")})
		if !errors.Is(err, ErrIdentityTaken) {
			t.Errorf("expected ErrIdentityTaken, got %v", err)
		}
	})

	t.Run("a double tap linking a new google account succeeds both times", func(t *testing.T) {
		e := newVerifyEnv(t)
		userID := verifiedUser(t, e)
		token := e.provider.token(t, googleClaims(uuid.NewString()), "k1")

		errs := make(chan error, 2)
		for range 2 {
			go func() {
				errs <- e.logins.linkProvider(ctx, userID, providerSignIn{Provider: ProviderGoogle, IDToken: token})
			}()
		}
		for range 2 {
			if err := <-errs; err != nil {
				t.Errorf("linkProvider failed: %v", err)
			}
		}
	})

	t.Run("a bad token is 400 invalid_token, not 401", func(t *testing.T) {
		e := newVerifyEnv(t)

		err := e.logins.linkProvider(ctx, verifiedUser(t, e), providerSignIn{Provider: ProviderGoogle, IDToken: "garbage"})
		if status, code := errorResponses.Lookup(err); status != http.StatusBadRequest || code != "invalid_token" {
			t.Errorf("expected 400 invalid_token, got %d %s", status, code)
		}
	})

	t.Run("linked logins show google once it is linked and apple never linked", func(t *testing.T) {
		e := newVerifyEnv(t)
		userID := verifiedUser(t, e)
		if got, err := e.logins.linkedLogins(ctx, userID); err != nil || got != (LinkedLogins{}) {
			t.Fatalf("before linking: got %+v, %v", got, err)
		}

		if err := e.logins.linkProvider(ctx, userID, providerSignIn{Provider: ProviderGoogle, IDToken: e.provider.token(t, googleClaims(uuid.NewString()), "k1")}); err != nil {
			t.Fatalf("linkProvider failed: %v", err)
		}

		if got, err := e.logins.linkedLogins(ctx, userID); err != nil || got != (LinkedLogins{Google: true}) {
			t.Errorf("after linking: got %+v, %v", got, err)
		}
	})

	t.Run("linked logins without a session is 401", func(t *testing.T) {
		s := newAuthTestServer(t)
		if rec := s.do(t, http.MethodGet, "/auth/me/logins", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("linking the same google account again changes nothing", func(t *testing.T) {
		e := newVerifyEnv(t)
		userID := verifiedUser(t, e)
		token := e.provider.token(t, googleClaims(uuid.NewString()), "k1")

		for range 2 {
			if err := e.logins.linkProvider(ctx, userID, providerSignIn{Provider: ProviderGoogle, IDToken: token}); err != nil {
				t.Fatalf("linkProvider failed: %v", err)
			}
		}
		if len(e.accounts.deleted) != 0 {
			t.Errorf("expected no deletions, got %v", e.accounts.deleted)
		}
	})
}

func appleEventToken(t *testing.T, p *testProvider, eventType, subject string) string {
	t.Helper()
	claims := struct {
		jwt.RegisteredClaims
		Events string `json:"events"`
	}{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:   appleIssuer,
			Audience: jwt.ClaimStrings{"com.uniezz"},
			IssuedAt: jwt.NewNumericDate(time.Now()),
		},
		Events: `{"type":"` + eventType + `","sub":"` + subject + `"}`,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "k1"
	signed, err := token.SignedString(p.key)
	if err != nil {
		t.Fatalf("sign event: %v", err)
	}
	return signed
}

func appleClaims(subject string) providerClaims {
	return providerClaims{RegisteredClaims: jwt.RegisteredClaims{
		Issuer:    appleIssuer,
		Audience:  jwt.ClaimStrings{"com.uniezz"},
		Subject:   subject,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}
}

func TestLogins_HandleAppleNotification(t *testing.T) {
	ctx := context.Background()

	appleUser := func(t *testing.T, e *verifyEnv, subject string) uuid.UUID {
		t.Helper()
		userID, err := e.logins.signInWithProvider(ctx, providerSignIn{Provider: ProviderApple, IDToken: e.provider.token(t, appleClaims(subject), "k1"), UniversityID: uniKUL})
		if err != nil {
			t.Fatalf("signInWithProvider failed: %v", err)
		}
		deleteUserOnCleanup(t, e.pool, userID)
		return userID
	}

	t.Run("revoking consent deletes an account with no other login", func(t *testing.T) {
		e := newVerifyEnv(t)
		subject := uuid.NewString()
		userID := appleUser(t, e, subject)

		if err := e.logins.handleAppleNotification(ctx, appleEventToken(t, e.provider, appleEventConsentRevoked, subject)); err != nil {
			t.Fatalf("handleAppleNotification failed: %v", err)
		}
		if len(e.accounts.deleted) != 1 || e.accounts.deleted[0] != userID {
			t.Errorf("expected %s to be deleted, got %v", userID, e.accounts.deleted)
		}
	})

	t.Run("revoking consent keeps an account that has a university login", func(t *testing.T) {
		e := newVerifyEnv(t)
		subject := uuid.NewString()
		userID := appleUser(t, e, subject)
		if err := e.logins.attach(ctx, userID, Identity{UniversityID: uniKUL, Email: kulEmail()}, VerifiedByEmail); err != nil {
			t.Fatalf("attach failed: %v", err)
		}

		if err := e.logins.handleAppleNotification(ctx, appleEventToken(t, e.provider, appleEventAccountDelete, subject)); err != nil {
			t.Fatalf("handleAppleNotification failed: %v", err)
		}
		if len(e.accounts.deleted) != 0 {
			t.Errorf("expected no deletions, got %v", e.accounts.deleted)
		}
		var n int
		if err := e.pool.QueryRow(ctx, "SELECT COUNT(*) FROM user_identities WHERE subject = $1", subject).Scan(&n); err != nil {
			t.Fatalf("count identities: %v", err)
		}
		if n != 0 {
			t.Errorf("expected the apple login to be removed, got %d", n)
		}
	})

	t.Run("other events change nothing", func(t *testing.T) {
		e := newVerifyEnv(t)
		subject := uuid.NewString()
		appleUser(t, e, subject)

		if err := e.logins.handleAppleNotification(ctx, appleEventToken(t, e.provider, "email-disabled", subject)); err != nil {
			t.Fatalf("handleAppleNotification failed: %v", err)
		}
		if len(e.accounts.deleted) != 0 {
			t.Errorf("expected no deletions, got %v", e.accounts.deleted)
		}
	})

	t.Run("a forged event is rejected", func(t *testing.T) {
		e := newVerifyEnv(t)
		other := newTestProvider(t)

		err := e.logins.handleAppleNotification(ctx, appleEventToken(t, other, appleEventAccountDelete, uuid.NewString()))
		if !errors.Is(err, ErrInvalidProviderToken) {
			t.Errorf("expected ErrInvalidProviderToken, got %v", err)
		}
	})
}

func TestModule_CleanupTasks(t *testing.T) {
	ctx := context.Background()

	t.Run("the logins of a deleted account are forgotten", func(t *testing.T) {
		e := newVerifyEnv(t)
		subject := uuid.NewString()
		userID := e.googleUser(t, subject)
		if _, err := e.pool.Exec(ctx, "UPDATE users SET deleted_at = NOW() WHERE id = $1", userID); err != nil {
			t.Fatalf("delete user: %v", err)
		}

		if err := e.module.forgetIdentities(ctx, ForgetIdentitiesArgs{}); err != nil {
			t.Fatalf("forgetIdentities failed: %v", err)
		}
		var n int
		if err := e.pool.QueryRow(ctx, "SELECT COUNT(*) FROM user_identities WHERE subject = $1", subject).Scan(&n); err != nil {
			t.Fatalf("count identities: %v", err)
		}
		if n != 0 {
			t.Errorf("expected the identity to be gone, got %d", n)
		}
	})

	t.Run("the logins of an account deleted for good are forgotten too", func(t *testing.T) {
		e := newVerifyEnv(t)
		subject := uuid.NewString()
		userID := e.googleUser(t, subject)
		if _, err := e.pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID); err != nil {
			t.Fatalf("delete user: %v", err)
		}
		var kept int
		if err := e.pool.QueryRow(ctx, "SELECT COUNT(*) FROM user_identities WHERE subject = $1", subject).Scan(&kept); err != nil || kept != 1 {
			t.Fatalf("expected the identity kept for revoking, got %d (%v)", kept, err)
		}

		if err := e.module.forgetIdentities(ctx, ForgetIdentitiesArgs{}); err != nil {
			t.Fatalf("forgetIdentities failed: %v", err)
		}
		var n int
		if err := e.pool.QueryRow(ctx, "SELECT COUNT(*) FROM user_identities WHERE subject = $1", subject).Scan(&n); err != nil {
			t.Fatalf("count identities: %v", err)
		}
		if n != 0 {
			t.Errorf("expected the identity to be gone, got %d", n)
		}
	})

	t.Run("an unverified account unused for months is deleted, a recent one is kept", func(t *testing.T) {
		e := newVerifyEnv(t)
		old := e.googleUser(t, uuid.NewString())
		recent := e.googleUser(t, uuid.NewString())
		if _, err := e.pool.Exec(ctx, "UPDATE users SET created_at = NOW() - INTERVAL '1 year' WHERE id = ANY($1)", []uuid.UUID{old, recent}); err != nil {
			t.Fatalf("age users: %v", err)
		}
		hash := GenerateSessionToken().Hash()
		if _, err := NewSessionRepository(database.New(e.pool)).CreateSession(ctx, recent, hash[:], time.Now().Add(time.Hour)); err != nil {
			t.Fatalf("create session: %v", err)
		}

		if err := e.module.deleteInactiveUnverified(ctx, DeleteInactiveUnverifiedArgs{}); err != nil {
			t.Fatalf("deleteInactiveUnverified failed: %v", err)
		}
		deletedOld, deletedRecent := false, false
		for _, id := range e.accounts.deleted {
			deletedOld = deletedOld || id == old
			deletedRecent = deletedRecent || id == recent
		}
		if !deletedOld || deletedRecent {
			t.Errorf("expected only %s deleted, got %v", old, e.accounts.deleted)
		}
	})
}

func TestUsosVerification_EndToEnd(t *testing.T) {
	sessionFor := func(t *testing.T, s *authTestServer, userID uuid.UUID) string {
		t.Helper()
		token := GenerateSessionToken()
		hash := token.Hash()
		if _, err := s.sessions.CreateSession(context.Background(), userID, hash[:], time.Now().Add(time.Hour)); err != nil {
			t.Fatalf("create session: %v", err)
		}
		return token.String()
	}
	unverifiedUser := func(t *testing.T, s *authTestServer) uuid.UUID {
		t.Helper()
		id, err := NewUserRepository(database.New(s.pool)).createUnverified(context.Background(), uniKUL, "", "")
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		deleteUserOnCleanup(t, s.pool, id)
		return id
	}

	t.Run("an unverified student verifies through USOS and moves to the USOS university", func(t *testing.T) {
		s := newAuthTestServer(t)
		userID := unverifiedUser(t, s)
		bearer := sessionFor(t, s, userID)

		rec := s.api.Post("/auth/me/usos", "Authorization: Bearer "+bearer, map[string]any{"university": "umcs", "platform": "mobile"})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		linkCode := redirectParams(t, s.callback(t), testMobileRedirectURL).Get("linkCode")
		if linkCode == "" {
			t.Fatal("expected ?linkCode")
		}
		if rec := s.api.Post("/auth/me/usos/confirm", "Authorization: Bearer "+bearer, map[string]any{"linkCode": linkCode}); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}

		var university string
		var usosID *string
		if err := s.pool.QueryRow(context.Background(), "SELECT university_id, usos_user_id FROM users WHERE id = $1", userID).Scan(&university, &usosID); err != nil {
			t.Fatalf("read user: %v", err)
		}
		if university != string(uniUMCS) || usosID == nil || *usosID != s.usos.user.ID {
			t.Errorf("expected umcs with the USOS id, got %s %v", university, usosID)
		}
	})

	t.Run("a USOS account of another student is ?error=already_registered", func(t *testing.T) {
		s := newAuthTestServer(t)
		s.start(t, PlatformMobile)
		if code := redirectParams(t, s.callback(t), testMobileRedirectURL).Get("code"); code == "" {
			t.Fatal("expected the first USOS login to create an account")
		}
		userID := unverifiedUser(t, s)

		rec := s.api.Post("/auth/me/usos", "Authorization: Bearer "+sessionFor(t, s, userID), map[string]any{"university": "umcs", "platform": "mobile"})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		linkCode := redirectParams(t, s.callback(t), testMobileRedirectURL).Get("linkCode")
		rec = s.api.Post("/auth/me/usos/confirm", "Authorization: Bearer "+sessionFor(t, s, userID), map[string]any{"linkCode": linkCode})
		expectJSONError(t, rec, http.StatusConflict, "already_registered")
	})

	t.Run("a link finished for another student cannot be confirmed", func(t *testing.T) {
		s := newAuthTestServer(t)
		starter := unverifiedUser(t, s)
		other := unverifiedUser(t, s)

		rec := s.api.Post("/auth/me/usos", "Authorization: Bearer "+sessionFor(t, s, starter), map[string]any{"university": "umcs", "platform": "mobile"})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		linkCode := redirectParams(t, s.callback(t), testMobileRedirectURL).Get("linkCode")

		rec = s.api.Post("/auth/me/usos/confirm", "Authorization: Bearer "+sessionFor(t, s, other), map[string]any{"linkCode": linkCode})
		expectJSONError(t, rec, http.StatusBadRequest, "invalid_code")
		var verified bool
		if err := s.pool.QueryRow(context.Background(), "SELECT verified_at IS NOT NULL FROM users WHERE id = $1", other).Scan(&verified); err != nil || verified {
			t.Errorf("expected the other student to stay unverified, got %v (%v)", verified, err)
		}
	})

	t.Run("confirming without a session is 401", func(t *testing.T) {
		s := newAuthTestServer(t)

		expectJSONError(t, s.api.Post("/auth/me/usos/confirm", map[string]any{"linkCode": "x"}), http.StatusUnauthorized, "unauthorized")
	})

	t.Run("starting without a session is 401", func(t *testing.T) {
		s := newAuthTestServer(t)

		expectJSONError(t, s.api.Post("/auth/me/usos", map[string]any{"university": "umcs", "platform": "mobile"}), http.StatusUnauthorized, "unauthorized")
	})
}

func TestVerifyStudentEmail(t *testing.T) {
	t.Run("a wrong code is 400 invalid_code, so the app keeps its session", func(t *testing.T) {
		f := newOTPLoginFixture()

		err := verifyStudentEmail(context.Background(), f.login, nil, uuid.New(), uniKUL, "jan@student.kul.pl", "000000")
		if status, code := errorResponses.Lookup(err); status != http.StatusBadRequest || code != "invalid_code" {
			t.Errorf("expected 400 invalid_code, got %d %s", status, code)
		}
	})
}
