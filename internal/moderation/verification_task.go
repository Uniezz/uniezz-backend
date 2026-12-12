package moderation

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

const (
	verificationReviewWindow = 14 * 24 * time.Hour
	verificationKeep         = 365 * 24 * time.Hour
	expireVerificationsEvery = time.Hour
	expireVerificationsBatch = 100
)

type AnnounceVerificationArgs struct{}

func (AnnounceVerificationArgs) Kind() string { return "moderation.announce-verification.v1" }

func (m Module) announceVerification(ctx context.Context, _ AnnounceVerificationArgs) error {
	if m.alerts == nil {
		return nil
	}
	n, err := m.verifications.countPending(ctx)
	if err != nil {
		return err
	}
	return m.alerts.Send(ctx, fmt.Sprintf("🎓 A student asked to verify with a student ID · %d pending in total · check the moderation panel", n))
}

type ExpireVerificationsArgs struct{}

func (ExpireVerificationsArgs) Kind() string { return "moderation.expire-verifications.v1" }

// expireVerifications declines requests nobody decided in time, so their photos do not wait forever, and prunes old decisions.
func (m Module) expireVerifications(ctx context.Context, _ ExpireVerificationsArgs) error {
	var expired []decidedVerificationRow
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		if expired, err = m.verifications.expire(ctx, verificationReviewWindow, expireVerificationsBatch); err != nil {
			return err
		}
		for _, row := range expired {
			if err := m.markPhotosDeleting(ctx, row); err != nil {
				return err
			}
			if err := m.push.Notify(ctx, push.SendArgs{Event: push.EventVerificationDeclined, RecipientIDs: []uuid.UUID{row.UserID}}); err != nil {
				return err
			}
		}
		return m.verifications.pruneDecided(ctx, verificationKeep)
	})
	if err != nil {
		return err
	}
	for _, row := range expired {
		m.deletePhotos(ctx, row)
	}
	return nil
}
