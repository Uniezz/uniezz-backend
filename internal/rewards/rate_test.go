package rewards

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

var errRollBack = errors.New("roll back")

func rateSeeds(t *testing.T, kind RateKind) []RateKey {
	t.Helper()
	rates, err := newModule(t, setupTestDB(t)).coinRates(context.Background())
	if err != nil {
		t.Fatalf("list rates: %v", err)
	}
	var keys []RateKey
	for _, r := range rates {
		if r.Kind == kind {
			keys = append(keys, r.Key)
		}
	}
	return keys
}

// Rates are global and other packages' tests are paid by them at the same time, so a test changes a rate
// only inside a transaction it rolls back.
func (e *testEnv) withRate(t *testing.T, key RateKey, amount int, run func(ctx context.Context)) {
	t.Helper()
	err := e.module.tx.WithTx(context.Background(), func(ctx context.Context) error {
		if _, err := e.module.updateCoinRate(ctx, key, amount); err != nil {
			t.Fatalf("update rate: %v", err)
		}
		run(ctx)
		return errRollBack
	})
	if !errors.Is(err, errRollBack) {
		t.Fatalf("transaction: %v", err)
	}
}

func TestCoinRates(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a student reads every rate and the enum lists them all", func(t *testing.T) {
		body := decode[struct{ Items []CoinRate }](t, e.api.Get("/rewards/rates", e.user(t).bearer), http.StatusOK)
		listed, _ := RateKey("").TransformSchema(nil, &huma.Schema{}).Extensions["x-extensible-enum"].([]any)
		if len(body.Items) != len(listed) || len(rateSeeds(t, RatePrice)) != len(priceKeys) {
			t.Errorf("rates = %+v, enum %v", body.Items, listed)
		}
	})

	t.Run("a new reward is paid from the next action on", func(t *testing.T) {
		user := newUser(t, e.pool)
		e.withRate(t, RateKey(ReasonFAQApproved), 7, func(ctx context.Context) {
			if paid, err := e.module.Grant(ctx, user, ReasonFAQApproved, nil, nil); err != nil || paid != 7 {
				t.Errorf("paid %d, %v; want 7", paid, err)
			}
		})
	})

	t.Run("a reward of 0 pays nothing, stays out of the history and counts the action once", func(t *testing.T) {
		user := newUser(t, e.pool)
		e.withRate(t, RateKey(ReasonFAQApproved), 0, func(ctx context.Context) {
			if paid, err := e.module.Grant(ctx, user, ReasonFAQApproved, nil, nil); err != nil || paid != 0 {
				t.Errorf("paid %d, %v; want 0", paid, err)
			}
			if items, _, err := e.module.grants(ctx, user, "", 10); err != nil || len(items) != 0 {
				t.Errorf("history = %v, %v; want empty", items, err)
			}
			if _, err := e.module.updateCoinRate(ctx, RateKey(ReasonFAQApproved), 5); err != nil {
				t.Fatal(err)
			}
			if paid, err := e.module.Grant(ctx, user, ReasonFAQApproved, nil, nil); err != nil || paid != 0 {
				t.Errorf("paid %d, %v for the same action; want 0", paid, err)
			}
		})
	})

	t.Run("a reward above the cap is refused while a price may reach it", func(t *testing.T) {
		if _, err := e.module.updateCoinRate(ctx, RateKey(ReasonWelcome), maxReward+1); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("err = %v, want ErrInvalidInput", err)
		}
		e.withRate(t, RateKey(SpendNameColor), maxReward+1, func(context.Context) {})
	})

	t.Run("only an admin sets a rate", func(t *testing.T) {
		path, body := "/rewards/rates/post_frame", map[string]any{"amount": 50}
		expectError(t, e.api.Put(path, e.user(t).bearer, body), http.StatusForbidden, "forbidden")
		admin := e.admin(t)
		if got := decode[CoinRate](t, e.api.Put(path, admin.bearer, body), http.StatusOK); got.Amount != 50 || got.Kind != RatePrice {
			t.Errorf("rate = %+v", got)
		}
		expectError(t, e.api.Put("/rewards/rates/unknown", admin.bearer, body), http.StatusNotFound, "not_found")
	})
}
