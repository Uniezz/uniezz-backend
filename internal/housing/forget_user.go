package housing

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/google/uuid"
)

// ForgetUser deletes the student's dorm reviews through the path a student
// takes, so rating counters stay right, and every dorm photo they uploaded,
// approved or not, with its image. Google Maps photos imported by a moderator
// count as theirs. It must run before media.ForgetUser and before the user row
// is deleted: the foreign keys of reviews and photos refuse both deletes.
var _ profile.UserForgetter = Module{}

func (m Module) ForgetUser(ctx context.Context, userID uuid.UUID) error {
	dormIDs, err := m.reviews.dormsReviewedBy(ctx, userID)
	if err != nil {
		return err
	}
	for _, id := range dormIDs {
		if err := m.deleteReview(ctx, userID, id); err != nil {
			return err
		}
	}

	photoIDs, err := m.photos.idsByUploader(ctx, userID)
	if err != nil {
		return err
	}
	for _, id := range photoIDs {
		if err := m.deletePhoto(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
