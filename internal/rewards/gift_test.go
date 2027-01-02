package rewards

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) gift(from testUser, key string, to uuid.UUID, amount int) *httptest.ResponseRecorder {
	return e.api.Post("/rewards/gifts", from.bearer, "Idempotency-Key: "+key, map[string]any{"userId": to, "amount": amount})
}

func TestGiveCoins(t *testing.T) {
	e := newTestEnv(t)
	admin := e.admin(t)

	t.Run("a gift adds to the balance and shows in the history", func(t *testing.T) {
		student := newUser(t, e.pool)
		decode[CoinGift](t, e.gift(admin, uuid.NewString(), student, 500), http.StatusCreated)
		gift := decode[CoinGift](t, e.gift(admin, uuid.NewString(), student, 20), http.StatusCreated)
		if gift.Balance != 520 || gift.Amount != 20 || gift.UserID != student {
			t.Errorf("gift = %+v, want 20 coins on a balance of 520", gift)
		}
		items, _, err := e.module.grants(context.Background(), student, "", 10)
		if err != nil || len(items) != 2 || items[0].Reason != ReasonStaffGift || items[0].Amount != 20 {
			t.Errorf("history = %+v, %v; want both gifts", items, err)
		}
		if sent := e.reminder.gifts[student]; !slices.Equal(sent, []int{500, 20}) {
			t.Errorf("pushes = %v, want one per gift", sent)
		}
	})

	t.Run("requests with one key at once pay once", func(t *testing.T) {
		student, key := newUser(t, e.pool), uuid.NewString()
		var wg sync.WaitGroup
		recs := make([]*httptest.ResponseRecorder, 5)
		for i := range recs {
			wg.Go(func() { recs[i] = e.gift(admin, key, student, 100) })
		}
		wg.Wait()
		for _, rec := range recs {
			if gift := decode[CoinGift](t, rec, http.StatusCreated); gift.Balance != 100 {
				t.Errorf("balance = %d, want 100", gift.Balance)
			}
		}
		if n := grantRows(t, e.pool, student); n != 1 {
			t.Errorf("rows = %d, want 1", n)
		}
		expectError(t, e.gift(admin, key, student, 200), http.StatusUnprocessableEntity, "idempotency_key_reused")
		if sent := e.reminder.gifts[student]; len(sent) != 1 {
			t.Errorf("pushes = %v, want one", sent)
		}
	})

	t.Run("a student that does not exist is not found", func(t *testing.T) {
		expectError(t, e.gift(admin, uuid.NewString(), uuid.New(), 5), http.StatusNotFound, "not_found")
	})

	t.Run("amounts outside 1 to 1000000 are refused", func(t *testing.T) {
		student := newUser(t, e.pool)
		for _, amount := range []int{-5, 0, 1000001} {
			if rec := e.gift(admin, uuid.NewString(), student, amount); rec.Code != http.StatusBadRequest {
				t.Errorf("%d coins: got %d, want 400: %s", amount, rec.Code, rec.Body)
			}
		}
		if n := grantRows(t, e.pool, student); n != 0 {
			t.Errorf("rows = %d, want 0", n)
		}
	})

	t.Run("only staff with the rewards permission may give coins", func(t *testing.T) {
		student := e.user(t)
		if rec := e.gift(student, uuid.NewString(), student.id, 5); rec.Code != http.StatusForbidden {
			t.Errorf("student got %d, want 403", rec.Code)
		}
		if rec := e.gift(testUser{bearer: "X-None: 1"}, uuid.NewString(), student.id, 5); rec.Code != http.StatusUnauthorized {
			t.Errorf("nobody got %d, want 401", rec.Code)
		}
	})
}
