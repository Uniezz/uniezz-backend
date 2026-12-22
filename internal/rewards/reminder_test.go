package rewards

import (
	"context"
	"slices"
	"testing"
)

func TestReminders(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("quests remind those idle today who did them lately", func(t *testing.T) {
		idle, busy, gone := e.user(t), e.user(t), e.user(t)
		for user, daysAgo := range map[testUser][]int{idle: {1, 3}, busy: {1, 0}, gone: {10}} {
			for _, d := range daysAgo {
				_, err := e.pool.Exec(ctx, `INSERT INTO daily_quests (user_id, day) VALUES ($1, (NOW() AT TIME ZONE $2)::date - $3::int)`, user.id, questZone, d)
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := e.module.sendQuestReminders(ctx); err != nil {
			t.Fatal(err)
		}
		for user, want := range map[testUser]bool{idle: true, busy: false, gone: false} {
			if got := slices.Contains(e.reminder.reminded, user.id); got != want {
				t.Errorf("user reminded = %v, want %v", got, want)
			}
		}
	})

	t.Run("the digest counts the week's likes and coins", func(t *testing.T) {
		u, quiet := e.user(t), e.user(t)
		for _, g := range []struct {
			reason Reason
			amount int
			age    string
		}{{ReasonLikeReceived, 1, "1 day"}, {ReasonLikeReceived, 1, "2 days"}, {ReasonComment, 3, "3 days"}, {ReasonLikeReceived, 1, "9 days"}} {
			_, err := e.pool.Exec(ctx, `INSERT INTO coin_grants (user_id, reason, ref_id, amount, created_at) VALUES ($1, $2, gen_random_uuid(), $3, NOW() - $4::interval)`, u.id, g.reason, g.amount, g.age)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := e.module.sendWeeklyDigests(ctx); err != nil {
			t.Fatal(err)
		}
		if got := e.reminder.digests[u.id]; got != [2]int{2, 5} {
			t.Errorf("digest = %v, want 2 likes and 5 coins", got)
		}
		if _, ok := e.reminder.digests[quiet.id]; ok {
			t.Error("a student who earned nothing got a digest")
		}
	})
}
