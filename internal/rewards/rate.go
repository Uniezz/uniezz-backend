package rewards

import (
	"context"
	"slices"
)

// maxReward keeps a typo in the admin panel from handing every student thousands of coins.
const maxReward = 1000

// RateKey is a Reason, for what an action pays, or a SpendReason, for what one costs.
type RateKey string

var priceKeys = []RateKey{RateKey(SpendNameColor), RateKey(SpendPostFrame), RateKey(SpendChatColor), RateKey(SpendSuperLike)}

func (m Module) coinRates(ctx context.Context) ([]CoinRate, error) {
	rows, err := m.rates.list(ctx)
	if err != nil {
		return nil, err
	}
	rates := make([]CoinRate, 0, len(rows))
	for _, row := range rows {
		rates = append(rates, toCoinRate(row))
	}
	return rates, nil
}

func (m Module) updateCoinRate(ctx context.Context, key RateKey, amount int) (*CoinRate, error) {
	if !slices.Contains(priceKeys, key) && amount > maxReward {
		return nil, ErrInvalidInput
	}
	if err := m.rates.update(ctx, key, amount); err != nil {
		return nil, err
	}
	rate := toCoinRate(rateRow{Key: key, Amount: amount})
	return &rate, nil
}

func toCoinRate(row rateRow) CoinRate {
	rate := CoinRate{Key: row.Key, Kind: RateReward, Amount: row.Amount}
	if slices.Contains(priceKeys, row.Key) {
		rate.Kind = RatePrice
	}
	return rate
}
