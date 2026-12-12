package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
)

// attach verifies an unverified account with a USOS or email login, which then also logs in to it.
func (l *logins) attach(ctx context.Context, userID uuid.UUID, id Identity, by VerifiedBy) error {
	id = id.normalized()
	u, err := lookupUniversity(ctx, l.universities, id.UniversityID)
	if err != nil {
		return err
	}
	if err := id.validate(u); err != nil {
		return err
	}
	return l.tx.WithTx(ctx, func(ctx context.Context) error {
		attached, err := l.users.attach(ctx, userID, id, by)
		if err != nil || !attached {
			return err
		}
		return l.initVerified(ctx, userID, id.Profile)
	})
}

const usosLinkTTL = 10 * time.Minute

// issueUsosLink keeps a finished USOS verification until the app that started it confirms it with the returned code.
func (l *logins) issueUsosLink(ctx context.Context, userID uuid.UUID, id Identity) (string, error) {
	code := GenerateSessionToken()
	hash := code.Hash()
	if err := l.usosLinks.create(ctx, hash[:], userID, id, usosLinkTTL); err != nil {
		return "", err
	}
	return code.String(), nil
}

func (l *logins) confirmUsosLink(ctx context.Context, userID uuid.UUID, code string) error {
	hash, err := HashTokenString(code)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWrongVerificationCode, err)
	}
	id, err := l.usosLinks.consume(ctx, hash[:], userID)
	if err != nil {
		return err
	}
	return l.attach(ctx, userID, id, VerifiedByUsos)
}

// verifyStudentEmail answers a wrong code with 400, as a 401 would make the app drop the student's session.
func verifyStudentEmail(ctx context.Context, otp *otpLogin, l *logins, userID uuid.UUID, universityID UniversityID, email, code string) error {
	id, err := otp.verify(ctx, universityID, email, code)
	if errors.Is(err, ErrInvalidCode) {
		return fmt.Errorf("%w: %w", ErrWrongVerificationCode, err)
	}
	if err != nil {
		return err
	}
	return l.attach(ctx, userID, id, VerifiedByEmail)
}

// Verify marks a student as verified by a reviewed document; moderation calls it inside its own transaction.
func (m Module) Verify(ctx context.Context, userID uuid.UUID) error {
	changed, err := m.logins.users.setVerified(ctx, userID, VerifiedByDocument)
	if err != nil {
		return err
	}
	if !changed {
		_, err := m.logins.users.isVerified(ctx, userID)
		return err
	}
	return m.logins.initVerified(ctx, userID, InitialProfile{})
}

// RevokeVerification takes back a verification made from a document.
func (m Module) RevokeVerification(ctx context.Context, userID uuid.UUID) error {
	return m.logins.users.unsetVerified(ctx, userID)
}

// IsVerified reports whether a student has verified their student status.
func (m Module) IsVerified(ctx context.Context, userID uuid.UUID) (bool, error) {
	return m.logins.users.isVerified(ctx, userID)
}

func (l *logins) initVerified(ctx context.Context, userID uuid.UUID, initial InitialProfile) error {
	if l.profiles == nil {
		return nil
	}
	return l.profiles.InitProfile(ctx, userID, initial)
}

func (l *logins) linkedLogins(ctx context.Context, userID uuid.UUID) (LinkedLogins, error) {
	providers, err := l.identities.listProviders(ctx, userID)
	if err != nil {
		return LinkedLogins{}, err
	}
	return LinkedLogins{Google: slices.Contains(providers, ProviderGoogle), Apple: slices.Contains(providers, ProviderApple)}, nil
}

// linkProvider lets a verified student also log in with Google or Apple. An account that had only this login moves
// to the student and is deleted; one that is verified keeps it.
func (l *logins) linkProvider(ctx context.Context, userID uuid.UUID, in providerSignIn) error {
	acc, err := l.providers.verify(ctx, in.Provider, in.IDToken)
	if errors.Is(err, ErrInvalidProviderToken) {
		return fmt.Errorf("%w: %w", ErrWrongProviderToken, err)
	}
	if err != nil {
		return err
	}
	refreshToken := l.appleRefreshToken(ctx, in)

	for range 2 {
		err = l.linkIdentity(ctx, userID, acc, refreshToken)
		if !errors.Is(err, errIdentityRaced) {
			break
		}
	}
	return err
}

func (l *logins) linkIdentity(ctx context.Context, userID uuid.UUID, acc providerAccount, refreshToken *string) error {
	return l.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := l.identities.deleteForgotten(ctx, acc.Provider, acc.Subject); err != nil {
			return err
		}
		existing, err := l.identities.get(ctx, acc.Provider, acc.Subject)
		if errors.Is(err, errIdentityNotFound) {
			return l.identities.create(ctx, userID, acc.Provider, acc.Subject, refreshToken)
		}
		if err != nil {
			return err
		}
		if existing.UserID != userID {
			if existing.Verified {
				return ErrIdentityTaken
			}
			if err := l.identities.move(ctx, acc.Provider, acc.Subject, userID); err != nil {
				return err
			}
			left, err := l.identities.countOtherLogins(ctx, existing.UserID, acc.Provider, acc.Subject)
			if err != nil {
				return err
			}
			if left == 0 && l.accounts != nil {
				if err := l.accounts.DeleteAccount(ctx, existing.UserID); err != nil {
					return err
				}
			}
		}
		if refreshToken == nil {
			return nil
		}
		return l.identities.setRefreshToken(ctx, acc.Provider, acc.Subject, *refreshToken)
	})
}

// appleRefreshToken is best-effort: the token only lets a deleted account be revoked at Apple, so logging in works without it.
func (l *logins) appleRefreshToken(ctx context.Context, in providerSignIn) *string {
	if in.Provider != ProviderApple || in.AuthorizationCode == "" || l.apple == nil {
		return nil
	}
	token, err := l.apple.exchange(ctx, in.AuthorizationCode)
	if err != nil {
		slog.WarnContext(ctx, "exchange apple authorization code", slog.Any("error", err))
		return nil
	}
	return &token
}
