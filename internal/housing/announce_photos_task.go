package housing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	announcePhotosTimeout  = 30 * time.Second
	announcePhotosAttempts = 5
)

type AnnouncePhotosArgs struct {
	DormID uuid.UUID `json:"dormId"`
	Added  int       `json:"added"`
}

func (AnnouncePhotosArgs) Kind() string { return "housing.announce-photos.v1" }

func (m Module) announcePhotos(ctx context.Context, args AnnouncePhotosArgs) error {
	dorm, err := m.dorms.get(ctx, nil, args.DormID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	pending, err := m.photos.countByStatus(ctx, PhotoStatusPending)
	if err != nil {
		return err
	}
	if pending == 0 {
		return nil
	}
	return m.moderators.Send(ctx, photosText(dorm.Name, args.Added, pending))
}

func photosText(dormName string, added, pending int) string {
	if added == 1 {
		return fmt.Sprintf("📷 1 new photo of %s waits for approval · %d pending in total", dormName, pending)
	}
	return fmt.Sprintf("📷 %d new photos of %s wait for approval · %d pending in total", added, dormName, pending)
}
