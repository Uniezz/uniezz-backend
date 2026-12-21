package rewards

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	testNameColorPrice    = 100
	testMessageColorPrice = 200
)

func (e *testEnv) give(t *testing.T, u testUser, coins int) {
	t.Helper()
	if err := e.module.coins.addToBalance(context.Background(), u.id, coins); err != nil {
		t.Fatalf("give coins: %v", err)
	}
}

func (e *testEnv) balance(t *testing.T, u testUser) int {
	t.Helper()
	coins, err := e.module.Balance(context.Background(), u.id)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	return coins
}

func (e *testEnv) spent(t *testing.T, u testUser) []CoinSpend {
	t.Helper()
	return decode[struct{ Items []CoinSpend }](t, e.api.Get("/rewards/me/spends", u.bearer), http.StatusOK).Items
}

func (e *testEnv) style(t *testing.T, u testUser) StudentStyle {
	t.Helper()
	var s StudentStyle
	err := e.pool.QueryRow(context.Background(), `
		SELECT st.name_hue, st.badge, st.frame, st.message_hue FROM users u LEFT JOIN student_styles st ON st.user_id = u.id WHERE u.id = $1`, u.id).
		Scan(&s.NameHue, &s.Badge, &s.Frame, &s.MessageHue)
	if err != nil {
		t.Fatalf("style: %v", err)
	}
	return s
}

func (e *testEnv) frame(t *testing.T, admin testUser, overrides map[string]any) ShopItem {
	t.Helper()
	body := map[string]any{
		"kind": "frame", "value": "t" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20], "price": 30, "onSale": true,
	}
	for k, v := range overrides {
		body[k] = v
	}
	item := decode[ShopItem](t, e.api.Post("/rewards/items", admin.bearer, body), http.StatusCreated)
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM owned_items WHERE item_id = $1", item.ID)
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM shop_items WHERE id = $1", item.ID)
	})
	return item
}

func (e *testEnv) mine(t *testing.T, u testUser, id uuid.UUID) *MyShopItem {
	t.Helper()
	for _, item := range decode[struct{ Items []MyShopItem }](t, e.api.Get("/rewards/me/items?limit=50", u.bearer), http.StatusOK).Items {
		if item.ID == id {
			return &item
		}
	}
	return nil
}

func TestNameColor(t *testing.T) {
	e := newTestEnv(t)
	const path = "/rewards/me/name-color"
	color := func(hue, price int) map[string]any { return map[string]any{"hue": hue, "price": price} }

	t.Run("each new colour costs its price and the current one is free", func(t *testing.T) {
		u := e.user(t)
		e.give(t, u, 250)
		for _, step := range []struct{ hue, left int }{{0, 150}, {0, 150}, {200, 50}} {
			got := decode[CoinBalance](t, e.api.Put(path, u.bearer, color(step.hue, testNameColorPrice)), http.StatusOK)
			if got.Coins != step.left || *e.style(t, u).NameHue != step.hue {
				t.Errorf("hue %d: coins %d, want %d", step.hue, got.Coins, step.left)
			}
		}
		if spent := e.spent(t, u); len(spent) != 2 || spent[0].Reason != SpendNameColor || spent[0].Amount != testNameColorPrice || spent[0].ItemKind != nil {
			t.Errorf("spends = %+v", spent)
		}
	})

	t.Run("too few coins or an old price change nothing", func(t *testing.T) {
		u := e.user(t)
		expectError(t, e.api.Put(path, u.bearer, color(10, testNameColorPrice)), http.StatusConflict, "not_enough_coins")
		e.give(t, u, 99)
		expectError(t, e.api.Put(path, u.bearer, color(10, testNameColorPrice)), http.StatusConflict, "not_enough_coins")
		expectError(t, e.api.Put(path, u.bearer, color(10, 1)), http.StatusConflict, "price_changed")
		if e.balance(t, u) != 99 || e.style(t, u).NameHue != nil || len(e.spent(t, u)) != 0 {
			t.Errorf("balance %d, style %+v", e.balance(t, u), e.style(t, u))
		}
	})

	t.Run("repeated taps at once pay once", func(t *testing.T) {
		u := e.user(t)
		e.give(t, u, 1000)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() { e.api.Put(path, u.bearer, color(77, testNameColorPrice)) })
		}
		wg.Wait()
		if got := e.balance(t, u); got != 900 {
			t.Errorf("balance = %d, want 900", got)
		}
	})

	t.Run("removing the colour is free and works twice", func(t *testing.T) {
		u := e.user(t)
		e.give(t, u, 100)
		decode[CoinBalance](t, e.api.Put(path, u.bearer, color(5, testNameColorPrice)), http.StatusOK)
		for range 2 {
			if rec := e.api.Delete(path, u.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("status %d", rec.Code)
			}
		}
		if e.style(t, u).NameHue != nil || e.balance(t, u) != 0 {
			t.Errorf("style %+v, balance %d", e.style(t, u), e.balance(t, u))
		}
	})

	t.Run("a hue outside the circle is refused", func(t *testing.T) {
		if rec := e.api.Put(path, e.user(t).bearer, color(360, testNameColorPrice)); rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("status %d", rec.Code)
		}
	})
}

func TestMessageColor(t *testing.T) {
	e := newTestEnv(t)
	const path = "/rewards/me/message-color"
	color := func(hue, price int) map[string]any { return map[string]any{"hue": hue, "price": price} }

	t.Run("a new colour costs its price, keeps the name colour and is removed for free", func(t *testing.T) {
		u := e.user(t)
		e.give(t, u, 500)
		decode[CoinBalance](t, e.api.Put("/rewards/me/name-color", u.bearer, color(10, testNameColorPrice)), http.StatusOK)
		for _, step := range []struct{ hue, left int }{{200, 200}, {200, 200}} {
			got := decode[CoinBalance](t, e.api.Put(path, u.bearer, color(step.hue, testMessageColorPrice)), http.StatusOK)
			if got.Coins != step.left || *e.style(t, u).MessageHue != step.hue || *e.style(t, u).NameHue != 10 {
				t.Errorf("hue %d: coins %d, style %+v", step.hue, got.Coins, e.style(t, u))
			}
		}
		if spent := e.spent(t, u); len(spent) != 2 || spent[0].Reason != SpendChatColor || spent[0].Amount != testMessageColorPrice {
			t.Errorf("spends = %+v", spent)
		}
		if rec := e.api.Delete(path, u.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("status %d", rec.Code)
		}
		if st := e.style(t, u); st.MessageHue != nil || st.NameHue == nil || e.balance(t, u) != 200 {
			t.Errorf("style %+v, balance %d", st, e.balance(t, u))
		}
	})

	t.Run("too few coins change nothing", func(t *testing.T) {
		u := e.user(t)
		expectError(t, e.api.Put(path, u.bearer, color(10, testMessageColorPrice)), http.StatusConflict, "not_enough_coins")
		if e.style(t, u).MessageHue != nil {
			t.Error("colour set without coins")
		}
	})
}

func TestShopItems(t *testing.T) {
	e := newTestEnv(t)
	admin := e.admin(t)
	price := map[string]any{"price": 30}
	path := func(i ShopItem) string { return "/rewards/me/items/" + i.ID.String() }

	t.Run("kind lists one shelf, paged on its own", func(t *testing.T) {
		u := e.user(t)
		first, second := e.frame(t, admin, nil), e.frame(t, admin, nil)
		list := func(query string) struct {
			Items      []MyShopItem
			NextCursor *string
		} {
			return decode[struct {
				Items      []MyShopItem
				NextCursor *string
			}](t, e.api.Get("/rewards/me/items?"+query, u.bearer), http.StatusOK)
		}
		page := list("kind=frame&limit=1")
		if len(page.Items) != 1 || page.Items[0].ID != second.ID || page.NextCursor == nil {
			t.Fatalf("first page = %+v", page)
		}
		if next := list("kind=frame&limit=1&cursor=" + *page.NextCursor); len(next.Items) != 1 || next.Items[0].ID != first.ID {
			t.Errorf("second page = %+v", next)
		}
		for _, item := range list("kind=perk&limit=50").Items {
			if item.Kind != ItemPerk {
				t.Errorf("kind=perk listed %+v", item)
			}
		}
		if rec := e.api.Get("/rewards/me/items?kind=hat", u.bearer); rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
			t.Errorf("unknown kind: status %d", rec.Code)
		}
	})

	t.Run("a bought frame is worn, replaced by another and taken off", func(t *testing.T) {
		u, first, second := e.user(t), e.frame(t, admin, nil), e.frame(t, admin, nil)
		e.give(t, u, 100)
		expectError(t, e.api.Put(path(first)+"/worn", u.bearer), http.StatusNotFound, "not_found")
		for i, item := range []ShopItem{first, first, second} {
			got := decode[CoinBalance](t, e.api.Put(path(item), u.bearer, price), http.StatusOK)
			if want := []int{70, 70, 40}[i]; got.Coins != want {
				t.Errorf("buy %d: coins %d, want %d", i, got.Coins, want)
			}
		}
		for _, item := range []ShopItem{first, second} {
			if rec := e.api.Put(path(item)+"/worn", u.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("wear: %d %s", rec.Code, rec.Body)
			}
			if got := e.style(t, u); got.Frame == nil || *got.Frame != item.Value || got.Badge != nil {
				t.Errorf("style = %+v", got)
			}
		}
		if a, b := e.mine(t, u, first.ID), e.mine(t, u, second.ID); a == nil || !a.Owned || a.Worn || b == nil || !b.Worn {
			t.Errorf("mine = %+v, %+v", a, b)
		}
		e.api.Delete(path(first)+"/worn", u.bearer)
		if e.style(t, u).Frame == nil {
			t.Error("taking off an item not worn removed the worn one")
		}
		e.api.Delete(path(second)+"/worn", u.bearer)
		if e.style(t, u).Frame != nil {
			t.Error("the frame is still worn")
		}
		if spent := e.spent(t, u); len(spent) != 2 || spent[0].ItemValue == nil || *spent[0].ItemValue != second.Value {
			t.Errorf("spends = %+v", spent)
		}
	})

	t.Run("a failed purchase leaves no item", func(t *testing.T) {
		u, item := e.user(t), e.frame(t, admin, nil)
		expectError(t, e.api.Put(path(item), u.bearer, price), http.StatusConflict, "not_enough_coins")
		e.give(t, u, 100)
		expectError(t, e.api.Put(path(item), u.bearer, map[string]any{"price": 1}), http.StatusConflict, "price_changed")
		expectError(t, e.api.Put("/rewards/me/items/"+uuid.NewString(), u.bearer, price), http.StatusNotFound, "not_found")
		if mine := e.mine(t, u, item.ID); mine == nil || mine.Owned || e.balance(t, u) != 100 {
			t.Errorf("mine = %+v, balance %d", mine, e.balance(t, u))
		}
	})

	t.Run("two purchases at once never overdraw", func(t *testing.T) {
		u, items := e.user(t), []ShopItem{e.frame(t, admin, nil), e.frame(t, admin, nil), e.frame(t, admin, nil)}
		e.give(t, u, 60)
		var wg sync.WaitGroup
		for _, item := range items {
			wg.Go(func() { e.api.Put(path(item), u.bearer, price) })
		}
		wg.Wait()
		if got := e.balance(t, u); got != 0 || len(e.spent(t, u)) != 2 {
			t.Errorf("balance %d, spends %d; want 0, 2", got, len(e.spent(t, u)))
		}
	})

	t.Run("an item off sale is hidden from the shop but kept by its owner", func(t *testing.T) {
		owner, other, item := e.user(t), e.user(t), e.frame(t, admin, nil)
		e.give(t, owner, 30)
		decode[CoinBalance](t, e.api.Put(path(item), owner.bearer, price), http.StatusOK)
		off := decode[ShopItem](t, e.api.Put("/rewards/items/"+item.ID.String(), admin.bearer, map[string]any{"price": 30, "onSale": false}), http.StatusOK)
		if off.OnSale {
			t.Error("still on sale")
		}
		if e.mine(t, owner, item.ID) == nil || e.mine(t, other, item.ID) != nil {
			t.Error("the owner must see it and others must not")
		}
		e.give(t, other, 30)
		expectError(t, e.api.Put(path(item), other.bearer, price), http.StatusNotFound, "not_found")
		decode[CoinBalance](t, e.api.Put(path(item), owner.bearer, price), http.StatusOK)
	})

	t.Run("an item is sold only between its dates", func(t *testing.T) {
		u := e.user(t)
		soon := e.frame(t, admin, map[string]any{"startsAt": time.Now().Add(time.Hour)})
		over := e.frame(t, admin, map[string]any{"endsAt": time.Now().Add(-time.Hour)})
		if e.mine(t, u, soon.ID) != nil || e.mine(t, u, over.ID) != nil {
			t.Error("an item outside its dates is on sale")
		}
	})

	t.Run("a value exists once and must fit its kind", func(t *testing.T) {
		item := e.frame(t, admin, nil)
		body := func(kind, value string) map[string]any {
			return map[string]any{"kind": kind, "value": value, "price": 1, "onSale": true}
		}
		expectError(t, e.api.Post("/rewards/items", admin.bearer, body("frame", item.Value)), http.StatusConflict, "item_exists")
		for _, bad := range []map[string]any{body("frame", "Cat Ears"), body("badge", "admin"), body("badge", "🐸 🐸"), body("badge", " ")} {
			expectError(t, e.api.Post("/rewards/items", admin.bearer, bad), http.StatusBadRequest, "invalid_input")
		}
		for _, good := range []string{"🐸", "❤️", "🏴‍☠️"} {
			if _, err := cleanItemValue(ItemBadge, good); err != nil {
				t.Errorf("%s refused: %v", good, err)
			}
		}
	})
}

func TestShopNeedsSessionAndRole(t *testing.T) {
	e := newTestEnv(t)
	student, id := e.user(t), uuid.NewString()
	price, item := map[string]any{"price": 1}, map[string]any{"kind": "badge", "value": "🐸", "price": 1, "onSale": true}
	terms := map[string]any{"price": 1, "onSale": true}

	for _, path := range []string{"/rewards/rates", "/rewards/me/spends", "/rewards/me/items", "/rewards/items", "/rewards/items/" + id} {
		expectError(t, e.api.Get(path), http.StatusUnauthorized, "unauthorized")
	}
	expectError(t, e.api.Put("/rewards/rates/welcome", map[string]any{"amount": 1}), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Post("/rewards/items", item), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Put("/rewards/items/"+id, terms), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Put("/rewards/me/items/"+id, price), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Put("/rewards/me/items/"+id+"/worn"), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Delete("/rewards/me/items/"+id+"/worn"), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Put("/rewards/me/name-color", map[string]any{"hue": 1, "price": 1}), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Delete("/rewards/me/name-color"), http.StatusUnauthorized, "unauthorized")
	expectError(t, e.api.Put("/rewards/me/message-color", map[string]any{"hue": 1, "price": 1}), http.StatusUnauthorized, "unauthorized")

	expectError(t, e.api.Get("/rewards/items", student.bearer), http.StatusForbidden, "forbidden")
	expectError(t, e.api.Get("/rewards/items/"+id, student.bearer), http.StatusForbidden, "forbidden")
	expectError(t, e.api.Post("/rewards/items", student.bearer, item), http.StatusForbidden, "forbidden")
	expectError(t, e.api.Put("/rewards/items/"+id, student.bearer, terms), http.StatusForbidden, "forbidden")
}
