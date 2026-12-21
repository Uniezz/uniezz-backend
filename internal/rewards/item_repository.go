package rewards

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

type itemRow struct {
	ID        uuid.UUID
	Kind      ItemKind
	Value     string
	Price     int
	OnSale    bool
	StartsAt  *time.Time
	EndsAt    *time.Time
	CreatedAt time.Time
}

type myItemRow struct {
	itemRow
	Owned bool
	Worn  bool
}

type itemCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type itemFilter struct {
	After *itemCursor
	Limit int
	Kind  ItemKind
}

const (
	itemColumns = "i.id, i.kind, i.value, i.price, i.on_sale, i.starts_at, i.ends_at, i.created_at"
	itemOnSale  = "i.on_sale AND (i.starts_at IS NULL OR i.starts_at <= NOW()) AND (i.ends_at IS NULL OR i.ends_at > NOW())"
)

func scanItem(row pgx.Row, extra ...any) (itemRow, error) {
	var i itemRow
	dest := append([]any{&i.ID, &i.Kind, &i.Value, &i.Price, &i.OnSale, &i.StartsAt, &i.EndsAt, &i.CreatedAt}, extra...)
	err := row.Scan(dest...)
	return i, err
}

type itemRepository struct {
	db database.DB
}

func newItemRepository(db database.DB) *itemRepository {
	return &itemRepository{db: db}
}

func (r *itemRepository) create(ctx context.Context, kind ItemKind, value string, t itemTerms) (*itemRow, error) {
	const query = `
		INSERT INTO shop_items AS i (kind, value, price, on_sale, starts_at, ends_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING ` + itemColumns
	row, err := scanItem(r.db.Conn(ctx).QueryRow(ctx, query, kind, value, t.Price, t.OnSale, t.StartsAt, t.EndsAt))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return nil, ErrItemExists
	}
	if err != nil {
		return nil, fmt.Errorf("create shop item: %w", err)
	}
	return &row, nil
}

func (r *itemRepository) get(ctx context.Context, id uuid.UUID) (*itemRow, error) {
	const query = `SELECT ` + itemColumns + ` FROM shop_items i WHERE i.id = $1`
	row, err := scanItem(r.db.Conn(ctx).QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get shop item: %w", err)
	}
	return &row, nil
}

func (r *itemRepository) salePrice(ctx context.Context, id uuid.UUID) (int, error) {
	const query = `SELECT i.price FROM shop_items i WHERE i.id = $1 AND ` + itemOnSale
	var price int
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&price)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get sale price: %w", err)
	}
	return price, nil
}

func (r *itemRepository) replace(ctx context.Context, id uuid.UUID, t itemTerms) (*itemRow, error) {
	const query = `
		UPDATE shop_items i SET price = $2, on_sale = $3, starts_at = $4, ends_at = $5
		WHERE i.id = $1
		RETURNING ` + itemColumns
	row, err := scanItem(r.db.Conn(ctx).QueryRow(ctx, query, id, t.Price, t.OnSale, t.StartsAt, t.EndsAt))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("replace shop item: %w", err)
	}
	return &row, nil
}

func (r *itemRepository) list(ctx context.Context, f itemFilter) ([]itemRow, error) {
	var args database.Args
	arg := args.Add

	query := `SELECT ` + itemColumns + ` FROM shop_items i`
	if f.After != nil {
		query += ` WHERE (i.created_at, i.id) < (` + arg(f.After.CreatedAt) + `, ` + arg(f.After.ID) + `)`
	}
	query += ` ORDER BY i.created_at DESC, i.id DESC LIMIT ` + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list shop items: %w", err)
	}
	defer rows.Close()

	var items []itemRow
	for rows.Next() {
		row, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("scan shop item: %w", err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list shop items: %w", err)
	}
	return items, nil
}

func (r *itemRepository) listMine(ctx context.Context, userID uuid.UUID, f itemFilter) ([]myItemRow, error) {
	var args database.Args
	arg := args.Add

	user := arg(userID)
	where := []string{"(o.id IS NOT NULL OR (" + itemOnSale + "))"}
	if f.Kind != "" {
		where = append(where, "i.kind = "+arg(f.Kind))
	}
	if f.After != nil {
		where = append(where, "(i.created_at, i.id) < ("+arg(f.After.CreatedAt)+", "+arg(f.After.ID)+")")
	}
	query := `
		SELECT ` + itemColumns + `, o.id IS NOT NULL,
			COALESCE(i.value = CASE i.kind WHEN ` + arg(ItemBadge) + ` THEN w.badge WHEN ` + arg(ItemFrame) + ` THEN w.frame END, FALSE)
		FROM shop_items i
		LEFT JOIN owned_items o ON o.item_id = i.id AND o.user_id = ` + user + `
		LEFT JOIN worn_styles w ON w.user_id = ` + user + `
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY i.created_at DESC, i.id DESC
		LIMIT ` + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list my shop items: %w", err)
	}
	defer rows.Close()

	var items []myItemRow
	for rows.Next() {
		var mine myItemRow
		row, err := scanItem(rows, &mine.Owned, &mine.Worn)
		if err != nil {
			return nil, fmt.Errorf("scan my shop item: %w", err)
		}
		mine.itemRow = row
		items = append(items, mine)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list my shop items: %w", err)
	}
	return items, nil
}

func (r *itemRepository) own(ctx context.Context, userID, itemID uuid.UUID) (bool, error) {
	const query = `INSERT INTO owned_items (user_id, item_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	result, err := r.db.Conn(ctx).Exec(ctx, query, userID, itemID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("own shop item: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *itemRepository) owns(ctx context.Context, userID uuid.UUID, kind ItemKind, value string) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1 FROM owned_items o JOIN shop_items i ON i.id = o.item_id
			WHERE o.user_id = $1 AND i.kind = $2 AND i.value = $3)`
	var found bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, kind, value).Scan(&found); err != nil {
		return false, fmt.Errorf("check owned item: %w", err)
	}
	return found, nil
}
