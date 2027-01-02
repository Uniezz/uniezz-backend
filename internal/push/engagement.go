package push

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

var _ rewards.Reminder = Module{}

// RemindQuests tells the students that today's quests still wait.
func (m Module) RemindQuests(ctx context.Context, userIDs []uuid.UUID) error {
	return m.Notify(ctx, SendArgs{Event: EventQuestsWaiting, RecipientIDs: userIDs})
}

// SendWeeklyDigest sums up a student's week: the likes their posts got and the coins they earned.
func (m Module) SendWeeklyDigest(ctx context.Context, userID uuid.UUID, likes, coins int) error {
	return m.Notify(ctx, SendArgs{Event: EventWeeklyDigest, RecipientIDs: []uuid.UUID{userID}, Count: likes, Coins: coins})
}

// SendCoinGift tells a student that staff gave them coins.
func (m Module) SendCoinGift(ctx context.Context, userID uuid.UUID, coins int) error {
	return m.Notify(ctx, SendArgs{Event: EventCoinGift, RecipientIDs: []uuid.UUID{userID}, Coins: coins})
}
