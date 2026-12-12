package auth

import (
	"context"
	"time"
)

const (
	unverifiedInactiveAfter = 180 * 24 * time.Hour
	deleteInactiveEvery     = 24 * time.Hour
	deleteInactiveBatch     = 100
	deleteInactiveTimeout   = 2 * time.Minute
)

type DeleteInactiveUnverifiedArgs struct{}

func (DeleteInactiveUnverifiedArgs) Kind() string { return "auth.delete-inactive-unverified.v1" }

func (m Module) deleteInactiveUnverified(ctx context.Context, _ DeleteInactiveUnverifiedArgs) error {
	if m.logins.accounts == nil {
		return nil
	}
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		ids, err := m.logins.users.listInactiveUnverified(ctx, unverifiedInactiveAfter, deleteInactiveBatch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := m.logins.accounts.DeleteAccount(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}
