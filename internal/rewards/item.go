package rewards

import (
	"context"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
)

type ItemKind string

const (
	ItemBadge ItemKind = "badge"
	ItemFrame ItemKind = "frame"
	ItemPerk  ItemKind = "perk"
)

const perkGIFAvatar = "gif_avatar"

type itemTerms struct {
	Price    int
	OnSale   bool
	StartsAt *time.Time
	EndsAt   *time.Time
}

func (t itemTerms) check() error {
	if t.StartsAt != nil && t.EndsAt != nil && !t.EndsAt.After(*t.StartsAt) {
		return ErrInvalidInput
	}
	return nil
}

type itemQuery struct {
	Cursor string
	Limit  int
	Kind   ItemKind
}

func (q itemQuery) filter() (itemFilter, error) {
	filter := itemFilter{Limit: q.Limit + 1, Kind: q.Kind}
	if q.Cursor != "" {
		var after itemCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return itemFilter{}, err
		}
		filter.After = &after
	}
	return filter, nil
}

func (m Module) createItem(ctx context.Context, kind ItemKind, value string, terms itemTerms) (*ShopItem, error) {
	value, err := cleanItemValue(kind, value)
	if err != nil {
		return nil, err
	}
	if err := terms.check(); err != nil {
		return nil, err
	}
	row, err := m.items.create(ctx, kind, value, terms)
	if err != nil {
		return nil, err
	}
	item := ShopItem(*row)
	return &item, nil
}

func (m Module) item(ctx context.Context, id uuid.UUID) (*ShopItem, error) {
	row, err := m.items.get(ctx, id)
	if err != nil {
		return nil, err
	}
	item := ShopItem(*row)
	return &item, nil
}

func (m Module) replaceItem(ctx context.Context, id uuid.UUID, terms itemTerms) (*ShopItem, error) {
	if err := terms.check(); err != nil {
		return nil, err
	}
	row, err := m.items.replace(ctx, id, terms)
	if err != nil {
		return nil, err
	}
	item := ShopItem(*row)
	return &item, nil
}

func (m Module) listItems(ctx context.Context, q itemQuery) ([]ShopItem, *string, error) {
	filter, err := q.filter()
	if err != nil {
		return nil, nil, err
	}
	rows, err := m.items.list(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last itemRow) any {
		return itemCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	items := make([]ShopItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, ShopItem(row))
	}
	return items, next, nil
}

func (m Module) myItems(ctx context.Context, userID uuid.UUID, q itemQuery) ([]MyShopItem, *string, error) {
	filter, err := q.filter()
	if err != nil {
		return nil, nil, err
	}
	rows, err := m.items.listMine(ctx, userID, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last myItemRow) any {
		return itemCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	items := make([]MyShopItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, MyShopItem{
			ID: row.ID, Kind: row.Kind, Value: row.Value, Price: row.Price, EndsAt: row.EndsAt, Owned: row.Owned, Worn: row.Worn,
		})
	}
	return items, next, nil
}

func (m Module) buyItem(ctx context.Context, userID, itemID uuid.UUID, price int) (int, error) {
	balance := 0
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		added, err := m.items.own(ctx, userID, itemID)
		if err != nil {
			return err
		}
		if added {
			current, err := m.items.salePrice(ctx, itemID)
			if err != nil {
				return err
			}
			if err := m.charge(ctx, userID, SpendItem, &itemID, current, price); err != nil {
				return err
			}
		}
		balance, err = m.coins.balance(ctx, userID)
		return err
	})
	return balance, err
}

// GiftItem buys an item for receiverID with giverID's coins and returns the item and the giver's balance.
func (m Module) GiftItem(ctx context.Context, giverID, receiverID, itemID uuid.UUID, price int) (*ShopItem, int, error) {
	var item *ShopItem
	balance := 0
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		added, err := m.items.own(ctx, receiverID, itemID)
		if err != nil {
			return err
		}
		if !added {
			return ErrAlreadyOwned
		}
		current, err := m.items.salePrice(ctx, itemID)
		if err != nil {
			return err
		}
		if err := m.charge(ctx, giverID, SpendGift, &itemID, current, price); err != nil {
			return err
		}
		if item, err = m.item(ctx, itemID); err != nil {
			return err
		}
		balance, err = m.coins.balance(ctx, giverID)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return item, balance, nil
}

func (m Module) MayUseGIFAvatar(ctx context.Context, userID uuid.UUID) (bool, error) {
	return m.items.owns(ctx, userID, ItemPerk, perkGIFAvatar)
}
