package campaigns

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

// batchSize is the most emails Resend takes in one call.
const batchSize = 100

type StartDueArgs struct{}

func (StartDueArgs) Kind() string { return "campaigns.start-due.v1" }

func (m Module) startDue(ctx context.Context, _ StartDueArgs) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		ids, err := m.campaigns.takeDue(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := m.start(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (m Module) start(ctx context.Context, id uuid.UUID) error {
	row, err := m.campaigns.get(ctx, id)
	if err != nil {
		return err
	}
	for ch, on := range map[channel]bool{channelPush: row.Push, channelEmail: row.Email} {
		if !on {
			continue
		}
		deliveries, err := m.deliveries.create(ctx, id, ch)
		if err != nil {
			return err
		}
		for batch := range slices.Chunk(deliveries, batchSize) {
			if err := m.jobs.Enqueue(ctx, SendBatchArgs{CampaignID: id, Channel: ch, DeliveryIDs: batch}); err != nil {
				return err
			}
		}
	}
	return nil
}
