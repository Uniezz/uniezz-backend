package stats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Uniezz/uniezz-backend/internal/posthog"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/telemetry"
	"github.com/google/uuid"
)

// PostHog keeps the request log for 14 days; the oldest day it still holds is cut short, so it is left out.
const activeUsersQuery = `
	SELECT toString(toDate(toTimeZone(timestamp, 'Europe/Warsaw'))) AS day, groupUniqArray(attributes['user_id'])
	FROM logs
	WHERE body = 'request' AND attributes['user_id'] != ''
		AND resource_attributes['deployment.environment.name'] = '%s'
		AND timestamp >= toStartOfDay(toTimeZone(now(), 'Europe/Warsaw')) - INTERVAL 13 DAY
	GROUP BY day
	ORDER BY day
	LIMIT 20`

func (m Module) activity(ctx context.Context) ([]ActivityDay, []profile.ProfileSummary, error) {
	rows, err := m.requests.Query(ctx, fmt.Sprintf(activeUsersQuery, strings.ReplaceAll(m.env, "'", "")))
	if err != nil {
		if !errors.Is(err, posthog.ErrDisabled) {
			telemetry.ReportError(ctx, "read activity", err)
		}
		return nil, nil, fmt.Errorf("%w: %w", ErrActivityUnavailable, err)
	}

	days := make([]ActivityDay, 0, len(rows))
	var userIDs []uuid.UUID
	for _, row := range rows {
		var day ActivityDay
		if len(row) != 2 {
			return nil, nil, fmt.Errorf("read activity: got %d columns", len(row))
		}
		if err := errors.Join(json.Unmarshal(row[0], &day.Date), json.Unmarshal(row[1], &day.StudentIDs)); err != nil {
			return nil, nil, fmt.Errorf("decode activity: %w", err)
		}
		days = append(days, day)
		userIDs = append(userIDs, day.StudentIDs...)
	}

	// Deleted accounts stay in the log but have no profile, so they are not counted either.
	summaries, err := m.profiles.Summaries(ctx, userIDs)
	if err != nil {
		return nil, nil, err
	}
	for i := range days {
		known := make([]uuid.UUID, 0, len(days[i].StudentIDs))
		for _, id := range days[i].StudentIDs {
			if _, ok := summaries[id]; ok {
				known = append(known, id)
			}
		}
		days[i].StudentIDs = known
	}
	students := make([]profile.ProfileSummary, 0, len(summaries))
	for _, summary := range summaries {
		students = append(students, summary)
	}
	return days, students, nil
}
