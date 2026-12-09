package profile

import (
	"context"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
)

func TestRewardReferral(t *testing.T) {
	e := newTestEnv(t)

	t.Run("the inviter gets a push about the friend who joined", func(t *testing.T) {
		inviter, friend := e.otpUser(t), e.otpUser(t)
		if _, _, err := e.module.RewardReferral(context.Background(), friend.id, inviter.id); err != nil {
			t.Fatal(err)
		}
		if got := e.push.of(push.EventReferral, inviter.id); len(got) != 1 || got[0].ActorID != friend.id {
			t.Errorf("referral pushes = %+v", got)
		}
	})
}
