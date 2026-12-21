package profile

import (
	"context"
	"errors"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

// giftAccountAge stops new accounts made for their welcome coins from passing them on as gifts.
const giftAccountAge = 7 * 24 * time.Hour

type giftChange struct {
	GiverID    uuid.UUID
	ReceiverID uuid.UUID
	ItemID     uuid.UUID
	Price      int
}

func (m Module) giveItem(ctx context.Context, c giftChange) (int, error) {
	if c.GiverID == c.ReceiverID {
		return 0, ErrInvalidInput
	}
	coins := 0
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := m.profiles.get(ctx, c.ReceiverID); err != nil {
			return err
		}
		hidden, err := m.profiles.hidden(ctx, c.GiverID, c.ReceiverID)
		if err != nil {
			return err
		}
		if hidden {
			return ErrNotFound
		}
		old, err := m.profiles.olderThan(ctx, c.GiverID, giftAccountAge)
		if err != nil {
			return err
		}
		if !old {
			return ErrAccountTooNew
		}

		var item *rewards.ShopItem
		if item, coins, err = m.rewards.GiftItem(ctx, c.GiverID, c.ReceiverID, c.ItemID, c.Price); err != nil {
			return giftError(err)
		}
		args := push.SendArgs{Event: push.EventGift, RecipientIDs: []uuid.UUID{c.ReceiverID}, ActorID: c.GiverID, ItemID: &item.ID}
		if item.Kind == rewards.ItemBadge {
			args.Preview = item.Value
		}
		return m.push.Notify(ctx, args)
	})
	if err != nil {
		return 0, err
	}
	return coins, nil
}

func giftError(err error) error {
	switch {
	case errors.Is(err, rewards.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, rewards.ErrAlreadyOwned):
		return ErrAlreadyOwned
	case errors.Is(err, rewards.ErrNotEnoughCoins):
		return ErrNotEnoughCoins
	case errors.Is(err, rewards.ErrPriceChanged):
		return ErrPriceChanged
	}
	return err
}
