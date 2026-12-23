package meetups

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
)

const (
	nearbyEvery = time.Hour
	// early evening, Europe/Warsaw, after the likes' reminder, which goes first when both are due
	nearbyHour  = 18
	nearbySince = 24 * time.Hour
)

type NearbyArgs struct{}

func (NearbyArgs) Kind() string { return "meetups.nearby.v1" }

// runs every hour and does its work only in the push's hour
func (m Module) announceNearby(ctx context.Context, _ NearbyArgs) error {
	zone, err := time.LoadLocation(announceZone)
	if err != nil {
		return fmt.Errorf("load %s: %w", announceZone, err)
	}
	if m.now().In(zone).Hour() != nearbyHour {
		return nil
	}
	return m.sendNearby(ctx)
}

func (m Module) sendNearby(ctx context.Context) error {
	rows, err := m.meetups.nearby(ctx, nearbySince, adultAge)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupsNearby, RecipientIDs: r.UserIDs, Count: r.Count}); err != nil {
			return err
		}
	}
	return nil
}
