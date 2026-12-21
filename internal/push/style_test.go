package push

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestActorStyle(t *testing.T) {
	e := newTestEnv(t)
	recipient, student := e.user(t, "pl"), e.user(t, "pl")
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO worn_styles (user_id, name_hue, badge, frame) VALUES ($1, 12, '🐸', 'cat_ears')", student.id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.module.notifications.upsert(context.Background(), []uuid.UUID{recipient.id}, notificationFields{Event: EventFollow, ActorID: student.id, GroupKey: student.id}); err != nil {
		t.Fatal(err)
	}
	items, _, err := e.module.listNotifications(context.Background(), notificationQuery{UserID: recipient.id, Limit: 5})
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %v, %v", items, err)
	}
	if s := items[0].Actor.Style; s.NameHue == nil || *s.NameHue != 12 || s.Badge == nil || *s.Badge != "🐸" || s.Frame == nil || *s.Frame != "cat_ears" {
		t.Errorf("style = %+v", s)
	}
}
