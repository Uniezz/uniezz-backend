package rewards

import (
	"context"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/jackc/pgx/v5"
)

type rateRow struct {
	Key    RateKey
	Amount int
}

type rateRepository struct {
	db database.DB
}

func newRateRepository(db database.DB) *rateRepository {
	return &rateRepository{db: db}
}

func (r *rateRepository) get(ctx context.Context, key RateKey) (int, error) {
	const query = `SELECT amount FROM coin_rates WHERE key = $1`
	var amount int
	err := r.db.Conn(ctx).QueryRow(ctx, query, key).Scan(&amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get coin rate: %w", err)
	}
	return amount, nil
}

func (r *rateRepository) list(ctx context.Context) ([]rateRow, error) {
	const query = `SELECT key, amount FROM coin_rates ORDER BY key`
	rows, err := r.db.Conn(ctx).Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list coin rates: %w", err)
	}
	defer rows.Close()

	var rates []rateRow
	for rows.Next() {
		var rate rateRow
		if err := rows.Scan(&rate.Key, &rate.Amount); err != nil {
			return nil, fmt.Errorf("scan coin rate: %w", err)
		}
		rates = append(rates, rate)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list coin rates: %w", err)
	}
	return rates, nil
}

func (r *rateRepository) update(ctx context.Context, key RateKey, amount int) error {
	const query = `UPDATE coin_rates SET amount = $2 WHERE key = $1`
	result, err := r.db.Conn(ctx).Exec(ctx, query, key, amount)
	if err != nil {
		return fmt.Errorf("update coin rate: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
