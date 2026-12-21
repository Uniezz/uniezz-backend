package rewards

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
)

type SpendReason string

const (
	SpendNameColor SpendReason = "name_color"
	SpendPostFrame SpendReason = "post_frame"
	SpendChatColor SpendReason = "chat_color"
	SpendSuperLike SpendReason = "super_like"
	SpendItem      SpendReason = "item"
	SpendGift      SpendReason = "gift"
)

// Spend takes the current rate of reason from userID's balance. price is what the student saw: when the
// rate is another one now, it takes nothing and returns ErrPriceChanged. Call it inside the transaction
// of the write the coins pay for, so a rolled-back write costs nothing.
func (m Module) Spend(ctx context.Context, userID uuid.UUID, reason SpendReason, refID *uuid.UUID, price int) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		rate, err := m.rates.get(ctx, RateKey(reason))
		if err != nil {
			return err
		}
		return m.charge(ctx, userID, reason, refID, rate, price)
	})
}

func (m Module) charge(ctx context.Context, userID uuid.UUID, reason SpendReason, refID *uuid.UUID, amount, price int) error {
	if amount != price {
		return ErrPriceChanged
	}
	if amount == 0 {
		return nil
	}
	if err := m.coins.takeFromBalance(ctx, userID, amount); err != nil {
		return err
	}
	return m.coins.addSpend(ctx, userID, reason, refID, amount)
}

func (m Module) spends(ctx context.Context, userID uuid.UUID, cursor string, limit int) ([]CoinSpend, *string, error) {
	var after *spendCursor
	if cursor != "" {
		after = &spendCursor{}
		if err := httpapi.DecodeCursor(cursor, after); err != nil {
			return nil, nil, err
		}
	}

	rows, err := m.coins.listSpends(ctx, userID, after, limit+1)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, limit, func(last spendRow) any {
		return spendCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}

	items := make([]CoinSpend, 0, len(rows))
	for _, row := range rows {
		items = append(items, CoinSpend{Reason: row.Reason, ItemKind: row.ItemKind, ItemValue: row.ItemValue, Amount: row.Amount, CreatedAt: row.CreatedAt})
	}
	return items, next, nil
}
