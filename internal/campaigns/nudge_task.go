package campaigns

import (
	"context"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
)

const (
	nudgeAfter = 24 * time.Hour
	nudgeUntil = 48 * time.Hour
)

type NudgeArgs struct{}

func (NudgeArgs) Kind() string { return "campaigns.nudge.v1" }

func (m Module) nudge(ctx context.Context, _ NudgeArgs) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		userIDs, err := m.nudges.take(ctx, nudgeAfter, nudgeUntil)
		if err != nil || len(userIDs) == 0 {
			return err
		}
		return m.push.Notify(ctx, push.SendArgs{Event: push.EventNudge, RecipientIDs: userIDs})
	})
}
