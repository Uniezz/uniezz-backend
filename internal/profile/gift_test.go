package profile

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

func (e *testEnv) shopItem(t *testing.T, kind, value string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO shop_items (id, kind, value, price, on_sale) VALUES ($1, $2, $3, 30, TRUE)`, id, kind, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM owned_items WHERE item_id = $1", id)
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM shop_items WHERE id = $1", id)
	})
	return id
}

func (e *testEnv) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestGift(t *testing.T) {
	e := newTestEnv(t)
	giver, receiver := e.otpUser(t), e.otpUser(t)
	badge := "🎁" + strings.Repeat("🎈", 1+int(uuid.New()[0])%5)
	item := e.shopItem(t, "badge", badge)
	path := "/profiles/" + receiver.id.String() + "/gifts/" + item.String()
	price := map[string]any{"price": 30}
	setCoins := func(n int) {
		e.exec(t, `INSERT INTO coin_balances (user_id, coins) VALUES ($1, $2) ON CONFLICT (user_id) DO UPDATE SET coins = $2`, giver.id, n)
	}

	expectError(t, e.api.Put(path, price), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Put(path, giver.bearer, price), http.StatusForbidden, "account_too_new")
	e.exec(t, "UPDATE users SET created_at = NOW() - INTERVAL '8 days' WHERE id = $1", giver.id)
	setCoins(0)
	expectError(t, e.api.Put(path, giver.bearer, price), http.StatusConflict, "not_enough_coins")
	setCoins(100)
	expectError(t, e.api.Put(path, giver.bearer, map[string]any{"price": 1}), http.StatusConflict, "price_changed")
	expectError(t, e.api.Put("/profiles/"+giver.id.String()+"/gifts/"+item.String(), giver.bearer, price), http.StatusBadRequest, "invalid_input")
	expectError(t, e.api.Put("/profiles/"+receiver.id.String()+"/gifts/"+uuid.NewString(), giver.bearer, price), http.StatusNotFound, "not_found")

	got := decode[rewards.CoinBalance](t, e.api.Put(path, giver.bearer, price), http.StatusOK)
	if got.Coins != 70 {
		t.Errorf("coins = %d, want 70", got.Coins)
	}
	expectError(t, e.api.Put(path, giver.bearer, price), http.StatusConflict, "already_owned")
	var owned bool
	if err := e.pool.QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM owned_items WHERE user_id = $1 AND item_id = $2)", receiver.id, item).Scan(&owned); err != nil || !owned {
		t.Errorf("owned = %v, %v", owned, err)
	}
	if sent := e.push.of(push.EventGift, receiver.id); len(sent) != 1 || sent[0].ActorID != giver.id || sent[0].Preview != badge {
		t.Errorf("notifications = %+v", sent)
	}
}

func TestGIFAvatar(t *testing.T) {
	e := newTestEnv(t)
	u := e.otpUser(t)
	gif := insertMedia(context.Background(), e.pool, u.id, "pending")
	e.exec(t, "UPDATE media SET content_type = 'image/gif' WHERE id = $1", gif)
	body := map[string]any{"avatarMediaId": gif.String()}

	expectError(t, e.api.Patch("/profile/me", u.bearer, body), http.StatusForbidden, "gif_locked")
	e.exec(t, "INSERT INTO owned_items (user_id, item_id) SELECT $1, id FROM shop_items WHERE kind = 'perk' AND value = 'gif_avatar'", u.id)
	decode[Profile](t, e.api.Patch("/profile/me", u.bearer, body), http.StatusOK)
	if got := mediaStatus(t, e.pool, gif); got != "ready" {
		t.Errorf("media status = %s", got)
	}
}
