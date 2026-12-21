package profile

import (
	"context"
	"net/http"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

func TestProfileStyle(t *testing.T) {
	e := newTestEnv(t)
	viewer, student := e.otpUser(t), e.otpUser(t)
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO worn_styles (user_id, name_hue, badge, frame) VALUES ($1, 12, '🐸', 'cat_ears')", student.id); err != nil {
		t.Fatal(err)
	}
	summaries, err := e.module.Summaries(context.Background(), []uuid.UUID{student.id})
	if err != nil {
		t.Fatal(err)
	}
	for where, s := range map[string]rewards.StudentStyle{
		"own profile":    decode[Profile](t, e.api.Get("/profile/me", student.bearer), http.StatusOK).Style,
		"public profile": decode[PublicProfile](t, e.api.Get("/profiles/"+student.id.String(), viewer.bearer), http.StatusOK).Style,
		"summary":        summaries[student.id].Style,
	} {
		if s.NameHue == nil || *s.NameHue != 12 || s.Badge == nil || *s.Badge != "🐸" || s.Frame == nil || *s.Frame != "cat_ears" {
			t.Errorf("%s style = %+v", where, s)
		}
	}
}
