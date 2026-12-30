package auth

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/text"
	"github.com/google/uuid"
)

const maxProviderNameLength = 100

type providerSignIn struct {
	Provider          Provider
	IDToken           string
	UniversityID      UniversityID
	AuthorizationCode string
	FirstName         string
	LastName          string
}

// AccountDeleter deletes a student's account the way deleting it from the app does.
type AccountDeleter interface {
	DeleteAccount(ctx context.Context, userID uuid.UUID) error
}

// signInWithProvider logs in with Google or Apple; a new account starts unverified.
func (l *logins) signInWithProvider(ctx context.Context, in providerSignIn) (uuid.UUID, error) {
	acc, err := l.providers.verify(ctx, in.Provider, in.IDToken)
	if err != nil {
		return uuid.Nil, err
	}
	if in.UniversityID != "" {
		if _, err := lookupUniversity(ctx, l.universities, in.UniversityID); err != nil {
			return uuid.Nil, err
		}
	} else if _, err := l.identities.get(ctx, acc.Provider, acc.Subject); errors.Is(err, errIdentityNotFound) {
		// before the Apple code exchange, so the code stays unused for the retry with a university
		return uuid.Nil, ErrUniversityRequired
	} else if err != nil {
		return uuid.Nil, err
	}
	if in.FirstName != "" || in.LastName != "" {
		acc.FirstName, acc.LastName = in.FirstName, in.LastName
	}
	acc.FirstName, acc.LastName = cleanProviderName(acc.FirstName), cleanProviderName(acc.LastName)

	refreshToken := l.appleRefreshToken(ctx, in)

	var userID uuid.UUID
	for range 2 {
		err = l.tx.WithTx(ctx, func(ctx context.Context) error {
			if err := l.identities.deleteForgotten(ctx, acc.Provider, acc.Subject); err != nil {
				return err
			}
			existing, err := l.identities.get(ctx, acc.Provider, acc.Subject)
			if err == nil {
				userID = existing.UserID
				if refreshToken != nil {
					if err := l.identities.setRefreshToken(ctx, acc.Provider, acc.Subject, *refreshToken); err != nil {
						return err
					}
				}
				return l.users.touchLogin(ctx, userID)
			}
			if !errors.Is(err, errIdentityNotFound) {
				return err
			}
			if in.UniversityID == "" {
				return ErrUniversityRequired
			}
			if userID, err = l.users.createUnverified(ctx, in.UniversityID, acc.FirstName, acc.LastName); err != nil {
				return err
			}
			// the welcome coins and the rest of InitProfile wait until the student is verified
			return l.identities.create(ctx, userID, acc.Provider, acc.Subject, refreshToken)
		})
		if !errors.Is(err, errIdentityRaced) {
			break
		}
	}
	if err != nil {
		return uuid.Nil, err
	}
	return userID, nil
}

func cleanProviderName(s string) string {
	s = text.Latin(text.Plain(s, false))
	if utf8.RuneCountInString(s) > maxProviderNameLength {
		return ""
	}
	return s
}
