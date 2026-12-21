package rewards

import (
	"context"

	"github.com/google/uuid"
)

// a colour the student buys for their whole style; column is a fixed name, never input
type styleColor struct {
	column string
	reason SpendReason
}

var (
	nameColor    = styleColor{column: "name_hue", reason: SpendNameColor}
	messageColor = styleColor{column: "message_hue", reason: SpendChatColor}
)

func (m Module) setColor(ctx context.Context, userID uuid.UUID, c styleColor, hue, price int) (int, error) {
	balance := 0
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		changed, err := m.styles.setHue(ctx, userID, c, hue)
		if err != nil {
			return err
		}
		if changed {
			if err := m.Spend(ctx, userID, c.reason, nil, price); err != nil {
				return err
			}
		}
		balance, err = m.coins.balance(ctx, userID)
		return err
	})
	return balance, err
}

func (m Module) removeColor(ctx context.Context, userID uuid.UUID, c styleColor) error {
	return m.styles.clearHue(ctx, userID, c)
}

func (m Module) wearItem(ctx context.Context, userID, itemID uuid.UUID) error {
	return m.styles.wear(ctx, userID, itemID)
}

func (m Module) takeOffItem(ctx context.Context, userID, itemID uuid.UUID) error {
	return m.styles.takeOff(ctx, userID, itemID)
}
