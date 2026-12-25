package profile

import "context"

const growthZone = "Europe/Warsaw"

type GrowthDay struct {
	Date     string `json:"date" format:"date" example:"2026-12-24"`
	Joined   int    `json:"joined" doc:"Students who finished onboarding that day" example:"29"`
	Verified int    `json:"verified" doc:"Onboarded students who became verified that day; one verified before onboarding counts on the day of onboarding" example:"21"`
}

// Growth has every day from the first onboarded student to today.
func (m Module) Growth(ctx context.Context) ([]GrowthDay, error) {
	rows, err := m.profiles.listGrowth(ctx, growthZone)
	if err != nil {
		return nil, err
	}
	days := make([]GrowthDay, 0, len(rows))
	for _, r := range rows {
		days = append(days, GrowthDay(r))
	}
	return days, nil
}
