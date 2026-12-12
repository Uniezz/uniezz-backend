package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	forgetIdentitiesEvery   = 10 * time.Minute
	forgetIdentitiesBatch   = 50
	forgetIdentitiesTimeout = 2 * time.Minute
)

type ForgetIdentitiesArgs struct{}

func (ForgetIdentitiesArgs) Kind() string { return "auth.forget-identities.v1" }

// forgetIdentities drops the Google and Apple logins of deleted accounts, revoking Apple's token first as Apple requires,
// and expired USOS verifications nobody confirmed.
func (m Module) forgetIdentities(ctx context.Context, _ ForgetIdentitiesArgs) error {
	if err := m.logins.usosLinks.deleteExpired(ctx); err != nil {
		return err
	}
	rows, err := m.logins.identities.listForgotten(ctx, forgetIdentitiesBatch)
	if err != nil {
		return err
	}
	var failed error
	for _, row := range rows {
		if row.RefreshToken != nil && m.logins.apple != nil {
			err := m.logins.apple.revoke(ctx, *row.RefreshToken)
			if errors.Is(err, ErrUpstream) {
				failed = err
				continue
			}
			if err != nil {
				slog.WarnContext(ctx, "apple token already invalid", slog.Any("error", err))
			}
		}
		if err := m.logins.identities.deleteByID(ctx, row.ID); err != nil {
			return err
		}
	}
	return failed
}
