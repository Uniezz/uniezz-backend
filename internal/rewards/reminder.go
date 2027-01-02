package rewards

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Reminder sends the pushes about coins and those that call a student back. Push imports rewards, so rewards declares what it
// needs and the push module provides it.
type Reminder interface {
	RemindQuests(ctx context.Context, userIDs []uuid.UUID) error
	SendWeeklyDigest(ctx context.Context, userID uuid.UUID, likes, coins int) error
	SendCoinGift(ctx context.Context, userID uuid.UUID, coins int) error
}

const (
	remindEvery = time.Hour
	// in the evening, Europe/Warsaw, when there is still time to finish the day's quests
	questReminderHour = 19
	// those who did quests on one of these last days and none today are reminded
	questReminderDays = 3
	// the week's digest goes on Sunday evening
	digestWeekday = time.Sunday
	digestHour    = 18
)

type RemindQuestsArgs struct{}

func (RemindQuestsArgs) Kind() string { return "rewards.remind-quests.v1" }

type WeeklyDigestArgs struct{}

func (WeeklyDigestArgs) Kind() string { return "rewards.weekly-digest.v1" }

func warsawNow() (time.Time, error) {
	zone, err := time.LoadLocation(questZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("load %s: %w", questZone, err)
	}
	return time.Now().In(zone), nil
}

// runs every hour and does its work only in the reminder's hour
func (m Module) remindQuests(ctx context.Context, _ RemindQuestsArgs) error {
	now, err := warsawNow()
	if err != nil || now.Hour() != questReminderHour {
		return err
	}
	return m.sendQuestReminders(ctx)
}

func (m Module) sendQuestReminders(ctx context.Context) error {
	ids, err := m.quests.idleToday(ctx, questZone, questReminderDays)
	if err != nil || len(ids) == 0 {
		return err
	}
	return m.reminder.RemindQuests(ctx, ids)
}

func (m Module) weeklyDigest(ctx context.Context, _ WeeklyDigestArgs) error {
	now, err := warsawNow()
	if err != nil || now.Weekday() != digestWeekday || now.Hour() != digestHour {
		return err
	}
	return m.sendWeeklyDigests(ctx)
}

// one push per student who earned coins this week: the likes their posts got and the coins they earned
func (m Module) sendWeeklyDigests(ctx context.Context) error {
	weeks, err := m.coins.lastWeek(ctx)
	if err != nil {
		return err
	}
	for _, w := range weeks {
		if err := m.reminder.SendWeeklyDigest(ctx, w.UserID, w.Likes, w.Coins); err != nil {
			return err
		}
	}
	return nil
}
