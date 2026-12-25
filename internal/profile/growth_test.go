package profile

import (
	"context"
	"testing"
)

func TestGrowth(t *testing.T) {
	e := newTestEnv(t)
	on := func(t *testing.T, date string) GrowthDay {
		t.Helper()
		days, err := e.module.Growth(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range days {
			if d.Date == date {
				return d
			}
		}
		return GrowthDay{}
	}

	t.Run("students count on the Warsaw day they joined and the day they were verified", func(t *testing.T) {
		early, late := e.otpUser(t), e.otpUser(t)
		// 23:30 UTC is already the next day in Warsaw; the second was verified before onboarding
		e.exec(t, "UPDATE users SET onboarded_at = '2001-05-01T23:30:00Z', verified_at = '2001-05-04T10:00:00Z' WHERE id = $1", early.id)
		e.exec(t, "UPDATE users SET onboarded_at = '2001-05-03T10:00:00Z', verified_at = '2001-05-01T10:00:00Z' WHERE id = $1", late.id)

		for date, want := range map[string]GrowthDay{
			"2001-05-01": {},
			"2001-05-02": {Date: "2001-05-02", Joined: 1},
			"2001-05-03": {Date: "2001-05-03", Joined: 1, Verified: 1},
			"2001-05-04": {Date: "2001-05-04", Verified: 1},
			"2001-05-05": {Date: "2001-05-05"},
		} {
			if got := on(t, date); got != want {
				t.Errorf("%s = %+v, want %+v", date, got, want)
			}
		}
	})
}
