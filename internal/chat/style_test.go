package chat

import (
	"context"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

func TestStudentStyle(t *testing.T) {
	e := newTestEnv(t)
	viewer, student := e.friends(t)
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO worn_styles (user_id, name_hue, badge, frame) VALUES ($1, 12, '🐸', 'cat_ears')", student.id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET onboarded_at = NOW() WHERE id = $1", student.id); err != nil {
		t.Fatal(err)
	}
	direct := e.direct(t, viewer, student)
	sent := e.send(t, student, direct.ID, "hej")
	cards, err := e.module.students.cards(context.Background(), viewer.id, []uuid.UUID{student.id})
	if err != nil || len(cards) != 1 {
		t.Fatalf("cards = %v, %v", cards, err)
	}
	for where, s := range map[string]rewards.StudentStyle{
		"peer": e.conversation(t, viewer, direct.ID).Peer.Style, "sender": sent.Sender.Style, "shared profile": cards[0].Style,
	} {
		if s.NameHue == nil || *s.NameHue != 12 || s.Badge == nil || *s.Badge != "🐸" || s.Frame == nil || *s.Frame != "cat_ears" {
			t.Errorf("%s style = %+v", where, s)
		}
	}
}
