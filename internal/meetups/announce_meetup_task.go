package meetups

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	announceTimeout  = 30 * time.Second
	announceAttempts = 5
	announceZone     = "Europe/Warsaw"
)

type AnnounceMeetupArgs struct {
	MeetupID uuid.UUID `json:"meetupId"`
}

func (AnnounceMeetupArgs) Kind() string { return "meetups.announce-meetup.v1" }

func (m Module) announceMeetup(ctx context.Context, args AnnounceMeetupArgs) error {
	row, err := m.meetups.getAny(ctx, args.MeetupID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.moderators.Send(ctx, meetupText(row))
}

func meetupText(row *meetupRow) string {
	startsAt := row.StartsAt
	if zone, err := time.LoadLocation(announceZone); err == nil {
		startsAt = startsAt.In(zone)
	}
	return fmt.Sprintf("📍 New meetup on the map: %s\n%s · %s · %d places\nid %s",
		row.Goal, row.Place, startsAt.Format("02.01 15:04"), row.Capacity, row.ID)
}
