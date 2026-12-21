package rewards

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) setNameColor(ctx context.Context, userID uuid.UUID, hue, price int) (int, error) {
	balance := 0
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		changed, err := m.styles.setNameHue(ctx, userID, hue)
		if err != nil {
			return err
		}
		if changed {
			if err := m.Spend(ctx, userID, SpendNameColor, nil, price); err != nil {
				return err
			}
		}
		balance, err = m.coins.balance(ctx, userID)
		return err
	})
	return balance, err
}

func (m Module) removeNameColor(ctx context.Context, userID uuid.UUID) error {
	return m.styles.clearNameHue(ctx, userID)
}

func (m Module) wearItem(ctx context.Context, userID, itemID uuid.UUID) error {
	return m.styles.wear(ctx, userID, itemID)
}

func (m Module) takeOffItem(ctx context.Context, userID, itemID uuid.UUID) error {
	return m.styles.takeOff(ctx, userID, itemID)
}
