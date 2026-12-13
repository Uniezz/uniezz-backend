package housing

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type PhotoSource string

const (
	PhotoSourceStaff   PhotoSource = "staff"
	PhotoSourceStudent PhotoSource = "student"
	PhotoSourceGoogle  PhotoSource = "google"
)

type PhotoStatus string

const (
	PhotoStatusPending  PhotoStatus = "pending"
	PhotoStatusApproved PhotoStatus = "approved"
)

type photoChange struct {
	DormID  uuid.UUID
	MediaID uuid.UUID
}

type photoQuery struct {
	DormID uuid.UUID
	Cursor string
	Limit  int
}

func (m Module) addPhoto(ctx context.Context, staffID uuid.UUID, change photoChange) (*DormPhoto, error) {
	return m.savePhoto(ctx, staffID, change, PhotoSourceStaff, PhotoStatusApproved)
}

func (m Module) proposePhoto(ctx context.Context, userID uuid.UUID, change photoChange) (*DormPhoto, error) {
	return m.savePhoto(ctx, userID, change, PhotoSourceStudent, PhotoStatusPending)
}

func (m Module) savePhoto(ctx context.Context, userID uuid.UUID, change photoChange, source PhotoSource, status PhotoStatus) (*DormPhoto, error) {
	if err := m.media.CheckUpload(ctx, change.MediaID, userID, media.KindDorm); err != nil {
		return nil, mediaError(err)
	}

	var id uuid.UUID
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if status == PhotoStatusPending {
			if err := m.allowCreate(ctx, userID); err != nil {
				return err
			}
		}
		if err := m.media.MarkReady(ctx, change.MediaID, userID, media.KindDorm); err != nil {
			return mediaError(err)
		}
		var err error
		id, _, err = m.photos.create(ctx, photoFields{
			DormID:     change.DormID,
			MediaID:    change.MediaID,
			UploadedBy: userID,
			Source:     source,
			Status:     status,
		})
		if err != nil || status != PhotoStatusPending {
			return err
		}
		return m.jobs.Enqueue(ctx, AnnouncePhotosArgs{DormID: change.DormID, Added: 1})
	})
	if err != nil {
		return nil, err
	}
	return m.getPhoto(ctx, id)
}

func (m Module) getPhoto(ctx context.Context, id uuid.UUID) (*DormPhoto, error) {
	row, err := m.photos.get(ctx, id)
	if err != nil {
		return nil, err
	}
	photo, err := m.toPhoto(ctx, *row)
	if err != nil {
		return nil, err
	}
	return &photo, nil
}

func (m Module) listPhotos(ctx context.Context, q photoQuery) ([]DormPhoto, *string, error) {
	after, err := decodePhotoCursor(q.Cursor)
	if err != nil {
		return nil, nil, err
	}
	if _, err := m.dorms.get(ctx, nil, q.DormID); err != nil {
		return nil, nil, err
	}
	return m.pagePhotos(ctx, photoFilter{DormID: &q.DormID, Status: PhotoStatusApproved, After: after, Limit: q.Limit + 1}, q.Limit)
}

func (m Module) listPendingPhotos(ctx context.Context, cursor string, limit int) ([]DormPhoto, *string, error) {
	after, err := decodePhotoCursor(cursor)
	if err != nil {
		return nil, nil, err
	}
	return m.pagePhotos(ctx, photoFilter{Status: PhotoStatusPending, After: after, Limit: limit + 1}, limit)
}

func (m Module) pagePhotos(ctx context.Context, filter photoFilter, limit int) ([]DormPhoto, *string, error) {
	rows, err := m.photos.list(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, limit, func(last photoRow) any {
		return photoCursor{CreatedAt: last.CreatedAt, ID: last.ID, Cover: last.IsCover}
	})
	if err != nil {
		return nil, nil, err
	}
	photos := make([]DormPhoto, 0, len(rows))
	for _, row := range rows {
		photo, err := m.toPhoto(ctx, row)
		if err != nil {
			return nil, nil, err
		}
		photos = append(photos, photo)
	}
	return photos, next, nil
}

func (m Module) approvePhoto(ctx context.Context, id uuid.UUID) (*DormPhoto, error) {
	if err := m.photos.setStatus(ctx, id, PhotoStatusApproved); err != nil {
		return nil, err
	}
	return m.getPhoto(ctx, id)
}

func (m Module) setCover(ctx context.Context, id uuid.UUID) error {
	return m.photos.setCover(ctx, id)
}

func (m Module) unsetCover(ctx context.Context, id uuid.UUID) error {
	return m.photos.unsetCover(ctx, id)
}

func (m Module) deletePhoto(ctx context.Context, id uuid.UUID) error {
	var mediaID uuid.UUID
	var found bool
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		mediaID, found, err = m.photos.delete(ctx, id)
		if err != nil || !found {
			return err
		}
		err = m.media.MarkDeleting(ctx, mediaID)
		if errors.Is(err, media.ErrNotFound) {
			found = false
			return nil
		}
		return err
	})
	if err != nil || !found {
		return err
	}

	if err := m.media.Delete(ctx, mediaID); err != nil {
		slog.WarnContext(ctx, "delete dorm photo media, left for cleanup", slog.String("media_id", mediaID.String()), slog.Any("error", err))
	}
	return nil
}

func (m Module) toPhoto(ctx context.Context, row photoRow) (DormPhoto, error) {
	url, err := m.media.URLOf(ctx, media.Ref{Kind: row.MediaKind, ObjectKey: row.ObjectKey})
	if err != nil {
		return DormPhoto{}, err
	}
	return DormPhoto{
		ID:        row.ID,
		DormID:    row.DormID,
		URL:       url,
		Source:    row.Source,
		Status:    row.Status,
		IsCover:   row.IsCover,
		CreatedAt: row.CreatedAt,
	}, nil
}

func mediaError(err error) error {
	if errors.Is(err, media.ErrNotFound) || errors.Is(err, media.ErrUploadMismatch) {
		return errors.Join(ErrInvalidMedia, err)
	}
	return err
}
