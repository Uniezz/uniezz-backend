package rewards

import (
	"context"

	"github.com/google/uuid"
)

type giftChange struct {
	Key     uuid.UUID
	ActorID uuid.UUID
	UserID  uuid.UUID
	Amount  int
}

// The grant keeps the key as its ref and the staff member as its actor, so a repeated key pays once
// and the ledger shows who gave the coins.
func (m Module) giveCoins(ctx context.Context, change giftChange) (*CoinGift, bool, error) {
	gift := &CoinGift{UserID: change.UserID, Amount: change.Amount}
	replayed := false
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		added, err := m.coins.addGrant(ctx, change.UserID, ReasonStaffGift, &change.Key, &change.ActorID, change.Amount)
		if err != nil {
			return err
		}
		if added {
			if err = m.coins.addToBalance(ctx, change.UserID, change.Amount); err == nil {
				err = m.reminder.SendCoinGift(ctx, change.UserID, change.Amount)
			}
		} else {
			replayed = true
			var given int
			given, err = m.coins.grantAmount(ctx, change.UserID, ReasonStaffGift, change.Key, change.ActorID)
			if err == nil && given != change.Amount {
				err = ErrKeyReused
			}
		}
		if err != nil {
			return err
		}
		gift.Balance, err = m.coins.balance(ctx, change.UserID)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return gift, replayed, nil
}
