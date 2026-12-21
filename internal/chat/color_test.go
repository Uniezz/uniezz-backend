package chat

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) give(t *testing.T, u testUser, coins int) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `
		INSERT INTO coin_balances (user_id, coins) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET coins = coin_balances.coins + EXCLUDED.coins`, u.id, coins); err != nil {
		t.Fatalf("give coins: %v", err)
	}
}

func colorPath(id uuid.UUID) string { return "/chat/conversations/" + id.String() + "/color" }

func TestConversationColor(t *testing.T) {
	e := newTestEnv(t)
	color := func(hue, price int) map[string]any { return map[string]any{"hue": hue, "price": price} }

	t.Run("either friend buys it for both and the same one again is free", func(t *testing.T) {
		a, b := e.friends(t)
		direct := e.direct(t, a, b)
		e.give(t, a, 200)
		for range 2 {
			got := decode[Conversation](t, e.api.Put(colorPath(direct.ID), a.bearer, color(0, 200)), http.StatusOK)
			if got.ColorHue == nil || *got.ColorHue != 0 {
				t.Fatalf("hue = %v", got.ColorHue)
			}
		}
		seen := e.conversation(t, b, direct.ID)
		if seen.ColorHue == nil || seen.LastMessage == nil || seen.LastMessage.Payload["event"] != "color_changed" || seen.LastSeq != 1 {
			t.Errorf("the friend sees %+v", seen)
		}
		expectError(t, e.api.Put(colorPath(direct.ID), b.bearer, color(5, 200)), http.StatusConflict, "not_enough_coins")
		expectError(t, e.api.Put(colorPath(direct.ID), b.bearer, color(5, 1)), http.StatusConflict, "price_changed")
		if got := e.conversation(t, b, direct.ID); *got.ColorHue != 0 || got.LastSeq != 1 {
			t.Errorf("a refused purchase changed %+v", got)
		}
		for range 2 {
			if rec := e.api.Delete(colorPath(direct.ID), b.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("status %d", rec.Code)
			}
		}
		if got := e.conversation(t, a, direct.ID); got.ColorHue != nil || got.LastSeq != 2 {
			t.Errorf("after removing: %+v", got)
		}
	})

	t.Run("only the owner colours a group", func(t *testing.T) {
		owner, member := e.friends(t)
		group := e.group(t, owner, "Kolory", member)
		e.give(t, member, 200)
		expectError(t, e.api.Put(colorPath(group.ID), member.bearer, color(5, 200)), http.StatusForbidden, "forbidden")
		expectError(t, e.api.Delete(colorPath(group.ID), member.bearer), http.StatusForbidden, "forbidden")
		e.give(t, owner, 200)
		decode[Conversation](t, e.api.Put(colorPath(group.ID), owner.bearer, color(5, 200)), http.StatusOK)
	})

	t.Run("strangers and guests are refused", func(t *testing.T) {
		a, b := e.friends(t)
		direct := e.direct(t, a, b)
		expectError(t, e.api.Put(colorPath(direct.ID), e.user(t).bearer, color(5, 200)), http.StatusNotFound, "not_found")
		expectError(t, e.api.Put(colorPath(direct.ID), color(5, 200)), http.StatusUnauthorized, "unauthorized")
		expectError(t, e.api.Delete(colorPath(direct.ID)), http.StatusUnauthorized, "unauthorized")
	})
}
