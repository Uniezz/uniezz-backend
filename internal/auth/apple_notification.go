package auth

import (
	"context"
	"errors"
)

const (
	appleEventConsentRevoked = "consent-revoked"
	appleEventAccountDelete  = "account-delete"
)

// handleAppleNotification drops an Apple login the student revoked or deleted, and deletes an account left without any login.
func (l *logins) handleAppleNotification(ctx context.Context, payload string) error {
	ev, err := l.providers.verifyAppleEvent(ctx, payload)
	if err != nil {
		return err
	}
	if ev.Type != appleEventConsentRevoked && ev.Type != appleEventAccountDelete {
		return nil
	}
	return l.tx.WithTx(ctx, func(ctx context.Context) error {
		existing, err := l.identities.get(ctx, ProviderApple, ev.Subject)
		if errors.Is(err, errIdentityNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := l.identities.delete(ctx, ProviderApple, ev.Subject); err != nil {
			return err
		}
		left, err := l.identities.countOtherLogins(ctx, existing.UserID, ProviderApple, ev.Subject)
		if err != nil || left > 0 || l.accounts == nil {
			return err
		}
		return l.accounts.DeleteAccount(ctx, existing.UserID)
	})
}
