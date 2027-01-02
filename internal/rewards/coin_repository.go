package rewards

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type grantRow struct {
	ID        uuid.UUID
	Reason    Reason
	Amount    int
	CreatedAt time.Time
}

type grantCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type spendRow struct {
	ID        uuid.UUID
	Reason    SpendReason
	ItemKind  *ItemKind
	ItemValue *string
	Amount    int
	CreatedAt time.Time
}

type spendCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type coinRepository struct {
	db database.DB
}

func newCoinRepository(db database.DB) *coinRepository {
	return &coinRepository{db: db}
}

func (r *coinRepository) addGrant(ctx context.Context, userID uuid.UUID, reason Reason, refID, actorID *uuid.UUID, amount int) (bool, error) {
	const query = `
		INSERT INTO coin_grants (user_id, reason, ref_id, actor_id, amount)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT DO NOTHING`

	result, err := r.db.Conn(ctx).Exec(ctx, query, userID, reason, refID, actorID, amount)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("add coin grant: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *coinRepository) grantAmount(ctx context.Context, userID uuid.UUID, reason Reason, refID, actorID uuid.UUID) (int, error) {
	const query = `SELECT amount FROM coin_grants WHERE user_id = $1 AND reason = $2 AND ref_id = $3 AND actor_id = $4`

	var amount int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, reason, refID, actorID).Scan(&amount); err != nil {
		return 0, fmt.Errorf("get coin grant: %w", err)
	}
	return amount, nil
}

func (r *coinRepository) addGrants(ctx context.Context, userID uuid.UUID, reason Reason, refIDs []uuid.UUID, amounts []int) (int, error) {
	const query = `
		WITH added AS (
			INSERT INTO coin_grants (user_id, reason, ref_id, amount)
			SELECT $1, $2, grant_ref, grant_amount
			FROM unnest($3::uuid[], $4::int[]) AS g(grant_ref, grant_amount)
			WHERE grant_amount > 0
			ON CONFLICT DO NOTHING
			RETURNING amount
		)
		SELECT COALESCE(SUM(amount), 0)::int FROM added`

	var total int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, reason, refIDs, amounts).Scan(&total); err != nil {
		return 0, fmt.Errorf("add coin grants: %w", err)
	}
	return total, nil
}

func (r *coinRepository) addToBalance(ctx context.Context, userID uuid.UUID, amount int) error {
	const query = `
		INSERT INTO coin_balances (user_id, coins)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET coins = coin_balances.coins + EXCLUDED.coins`

	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID, amount); err != nil {
		return fmt.Errorf("add to coin balance: %w", err)
	}
	return nil
}

func (r *coinRepository) takeFromBalance(ctx context.Context, userID uuid.UUID, amount int) error {
	const query = `UPDATE coin_balances SET coins = coins - $2 WHERE user_id = $1 AND coins >= $2`
	result, err := r.db.Conn(ctx).Exec(ctx, query, userID, amount)
	if err != nil {
		return fmt.Errorf("take from coin balance: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotEnoughCoins
	}
	return nil
}

func (r *coinRepository) addSpend(ctx context.Context, userID uuid.UUID, reason SpendReason, refID *uuid.UUID, amount int) error {
	const query = `INSERT INTO coin_spends (user_id, reason, ref_id, amount) VALUES ($1, $2, $3, $4)`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID, reason, refID, amount); err != nil {
		return fmt.Errorf("add coin spend: %w", err)
	}
	return nil
}

func (r *coinRepository) listSpends(ctx context.Context, userID uuid.UUID, after *spendCursor, limit int) ([]spendRow, error) {
	args := database.Args{userID}
	arg := args.Add

	where := ""
	if after != nil {
		where = " AND (s.created_at, s.id) < (" + arg(after.CreatedAt) + ", " + arg(after.ID) + ")"
	}
	query := `
		SELECT s.id, s.reason, i.kind, i.value, s.amount, s.created_at
		FROM coin_spends s
		LEFT JOIN shop_items i ON i.id = s.ref_id AND s.reason IN (` + arg(SpendItem) + `, ` + arg(SpendGift) + `)
		WHERE s.user_id = $1` + where + `
		ORDER BY s.created_at DESC, s.id DESC
		LIMIT ` + arg(limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list coin spends: %w", err)
	}
	defer rows.Close()

	var spends []spendRow
	for rows.Next() {
		var s spendRow
		if err := rows.Scan(&s.ID, &s.Reason, &s.ItemKind, &s.ItemValue, &s.Amount, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan coin spend: %w", err)
		}
		spends = append(spends, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list coin spends: %w", err)
	}
	return spends, nil
}

func (r *coinRepository) balance(ctx context.Context, userID uuid.UUID) (int, error) {
	var coins int
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT coins FROM coin_balances WHERE user_id = $1`, userID).Scan(&coins)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get coin balance: %w", err)
	}
	return coins, nil
}

func (r *coinRepository) listGrants(ctx context.Context, userID uuid.UUID, after *grantCursor, limit int) ([]grantRow, error) {
	args := database.Args{userID}
	arg := args.Add

	where := ""
	if after != nil {
		where = " AND (created_at, id) < (" + arg(after.CreatedAt) + ", " + arg(after.ID) + ")"
	}
	query := `
		SELECT id, reason, amount, created_at
		FROM coin_grants
		WHERE user_id = $1 AND amount > 0` + where + `
		ORDER BY created_at DESC, id DESC
		LIMIT ` + arg(limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list coin grants: %w", err)
	}
	defer rows.Close()

	var grants []grantRow
	for rows.Next() {
		var g grantRow
		if err := rows.Scan(&g.ID, &g.Reason, &g.Amount, &g.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan coin grant: %w", err)
		}
		grants = append(grants, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list coin grants: %w", err)
	}
	return grants, nil
}

type weekRow struct {
	UserID uuid.UUID
	Likes  int
	Coins  int
}

// lastWeek sums, per student who earned coins in the last seven days, the likes their posts got and the coins.
func (r *coinRepository) lastWeek(ctx context.Context) ([]weekRow, error) {
	const query = `
		SELECT user_id, COUNT(*) FILTER (WHERE reason = $1)::int, SUM(amount)::int
		FROM coin_grants
		WHERE created_at > NOW() - INTERVAL '7 days'
		GROUP BY user_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, ReasonLikeReceived)
	if err != nil {
		return nil, fmt.Errorf("sum last week's grants: %w", err)
	}
	weeks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (weekRow, error) {
		var w weekRow
		err := row.Scan(&w.UserID, &w.Likes, &w.Coins)
		return w, err
	})
	if err != nil {
		return nil, fmt.Errorf("sum last week's grants: %w", err)
	}
	return weeks, nil
}
