package meetups

import (
	"context"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

const (
	taskTimeout  = time.Minute
	taskAttempts = 3
	remindEvery  = 5 * time.Minute
	remindBefore = 2 * time.Hour
)

type RemindRequestsArgs struct{}

func (RemindRequestsArgs) Kind() string { return "meetups.remind-requests.v1" }

func (m Module) remindRequests(ctx context.Context, _ RemindRequestsArgs) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		rows, err := m.meetups.markReminded(ctx, remindBefore)
		if err != nil {
			return err
		}
		for _, r := range rows {
			err := m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupRequestsWaiting, RecipientIDs: []uuid.UUID{r.AuthorID}, MeetupID: &r.ID, Preview: r.Goal, Count: r.Waiting})
			if err != nil {
				return err
			}
		}
		return nil
	})
}
