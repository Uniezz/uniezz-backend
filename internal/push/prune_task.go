package push

import (
	"context"
	"time"
)

const (
	deliveryAge     = 24 * time.Hour
	notificationAge = 30 * 24 * time.Hour
)

type PruneArgs struct{}

func (PruneArgs) Kind() string { return "push.prune.v1" }

func (m Module) prune(ctx context.Context, _ PruneArgs) error {
	if err := m.deliveries.prune(ctx, deliveryAge); err != nil {
		return err
	}
	return m.notifications.prune(ctx, notificationAge)
}
