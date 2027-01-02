package rewards

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type Reason string

const (
	ReasonWelcome         Reason = "welcome"
	ReasonLikeGiven       Reason = "like_given"
	ReasonLikeReceived    Reason = "like_received"
	ReasonComment         Reason = "comment"
	ReasonProfileComplete Reason = "profile_complete"
	ReasonBirthDate       Reason = "birth_date"
	ReasonReferral        Reason = "referral"
	ReasonReferralJoined  Reason = "referral_joined"
	ReasonDailyQuests     Reason = "daily_quests"
	ReasonFAQApproved     Reason = "faq_approved"
	ReasonChallenge       Reason = "challenge"
	ReasonCourseRated     Reason = "course_rated"
	ReasonProfessorRated  Reason = "professor_rated"
	ReasonFileUploaded    Reason = "file_uploaded"
	ReasonDormReviewed    Reason = "dorm_reviewed"
	ReasonStaffGift       Reason = "staff_gift"
)

// Grant pays userID for one action, at most once per (reason, refID, actorID), counts a paid action
// towards the student's challenges, and returns the coins it paid, challenge rewards included: 0 when
// the action was already paid. Call it inside the transaction of the write that earns the coins, so a
// rolled-back write pays nothing.
func (m Module) Grant(ctx context.Context, userID uuid.UUID, reason Reason, refID, actorID *uuid.UUID) (int, error) {
	paid := 0
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		amount, err := m.rates.get(ctx, RateKey(reason))
		if err != nil {
			return fmt.Errorf("grant coins for %q: %w", reason, err)
		}
		added, err := m.coins.addGrant(ctx, userID, reason, refID, actorID, amount)
		if err != nil || !added {
			return err
		}
		paid = amount
		if amount > 0 {
			if err := m.coins.addToBalance(ctx, userID, amount); err != nil {
				return err
			}
		}
		action, ok := grantActions[reason]
		if !ok {
			return nil
		}
		bonus, err := m.Track(ctx, userID, action)
		paid += bonus
		return err
	})
	return paid, err
}

func (m Module) Balance(ctx context.Context, userID uuid.UUID) (int, error) {
	return m.coins.balance(ctx, userID)
}
