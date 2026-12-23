package meetups

import (
	"context"

	"github.com/google/uuid"
)

const reportTargetMeetup = "meetup"

// ReportTarget returns the author of a reported meetup and a copy of what
// was reported, kept with the report.
func (m Module) ReportTarget(ctx context.Context, _ uuid.UUID, targetType string, id uuid.UUID) (uuid.UUID, map[string]any, error) {
	if targetType != reportTargetMeetup {
		return uuid.Nil, nil, ErrNotFound
	}
	row, err := m.meetups.getAny(ctx, id)
	if err != nil {
		return uuid.Nil, nil, err
	}
	return row.AuthorID, map[string]any{"goal": row.Goal, "place": row.Place, "startsAt": row.StartsAt}, nil
}
