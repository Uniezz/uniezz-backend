package study

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
)

const (
	newReviewsEvery = time.Hour
	// noon, Europe/Warsaw: hours after most reviews, so the push does not point at who has just written one
	newReviewsHour     = 12
	newReviewsZone     = "Europe/Warsaw"
	newReviewsSince    = 24 * time.Hour
	newReviewsTimeout  = time.Minute
	newReviewsAttempts = 3
)

type NewReviewsArgs struct{}

func (NewReviewsArgs) Kind() string { return "study.new-reviews.v1" }

// runs every hour and does its work only in the push's hour
func (m Module) announceNewReviews(ctx context.Context, _ NewReviewsArgs) error {
	zone, err := time.LoadLocation(newReviewsZone)
	if err != nil {
		return fmt.Errorf("load %s: %w", newReviewsZone, err)
	}
	if time.Now().In(zone).Hour() != newReviewsHour {
		return nil
	}
	return m.sendNewReviews(ctx)
}

// tells those who rated or reviewed a professor that someone else wrote a review, without saying who
func (m Module) sendNewReviews(ctx context.Context) error {
	rows, err := m.reviews.newSince(ctx, newReviewsSince)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := m.push.Notify(ctx, push.SendArgs{Event: push.EventProfessorReview, RecipientIDs: r.UserIDs, ProfessorID: &r.ProfessorID, Preview: r.Name}); err != nil {
			return err
		}
	}
	return nil
}
