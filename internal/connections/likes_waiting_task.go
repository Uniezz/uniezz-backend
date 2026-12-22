package connections

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

const (
	likesWaitingEvery = time.Hour
	// late afternoon, Europe/Warsaw, once lectures end
	likesWaitingHour = 17
	likesWaitingZone = "Europe/Warsaw"
)

type LikesWaitingArgs struct{}

func (LikesWaitingArgs) Kind() string { return "connections.likes-waiting.v1" }

// runs every hour and does its work only in the reminder's hour
func (m Module) likesWaiting(ctx context.Context, _ LikesWaitingArgs) error {
	zone, err := time.LoadLocation(likesWaitingZone)
	if err != nil {
		return fmt.Errorf("load %s: %w", likesWaitingZone, err)
	}
	if time.Now().In(zone).Hour() != likesWaitingHour {
		return nil
	}
	return m.sendLikesWaiting(ctx)
}

// tells each student liked by someone new since yesterday how many likes wait for an answer
func (m Module) sendLikesWaiting(ctx context.Context) error {
	waiting, err := m.discovery.likesWaiting(ctx)
	if err != nil {
		return err
	}
	for _, w := range waiting {
		if err := m.push.Notify(ctx, push.SendArgs{Event: push.EventLikesWaiting, RecipientIDs: []uuid.UUID{w.UserID}, Count: w.Count}); err != nil {
			return err
		}
	}
	return nil
}
