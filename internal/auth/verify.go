package auth

import (
	"context"
	"errors"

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
		return l.initVerified(ctx, userID)
	})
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
	return m.logins.initVerified(ctx, userID)
}

// RevokeVerification takes back a verification made from a document.
func (m Module) RevokeVerification(ctx context.Context, userID uuid.UUID) error {
	return m.logins.users.unsetVerified(ctx, userID)
}

// IsVerified reports whether a student has verified their student status.
func (m Module) IsVerified(ctx context.Context, userID uuid.UUID) (bool, error) {
	return m.logins.users.isVerified(ctx, userID)
}

func (l *logins) initVerified(ctx context.Context, userID uuid.UUID) error {
	if l.profiles == nil {
		return nil
	}
	return l.profiles.InitProfile(ctx, userID, InitialProfile{})
}

// linkProvider lets a verified student also log in with Google or Apple. An account that had only this login moves
// to the student and is deleted; one that is verified keeps it.
func (l *logins) linkProvider(ctx context.Context, userID uuid.UUID, in providerSignIn) error {
	acc, err := l.providers.verify(ctx, in.Provider, in.IDToken)
	if err != nil {
		return err
	}
	var refreshToken *string
	if in.Provider == ProviderApple && in.AuthorizationCode != "" && l.apple != nil {
		token, err := l.apple.exchange(ctx, in.AuthorizationCode)
		if err != nil {
			return err
		}
		refreshToken = &token
	}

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
