package push

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
)

type notificationQuery struct {
	UserID uuid.UUID
	Cursor string
	Limit  int
}

func (m Module) listNotifications(ctx context.Context, q notificationQuery) ([]Notification, *string, error) {
	filter := notificationFilter{UserID: q.UserID, Limit: q.Limit + 1}
	if q.Cursor != "" {
		var after notificationCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return nil, nil, err
		}
		filter.After = &after
	}
	rows, err := m.notifications.list(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last notificationRow) any {
		return notificationCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}

	items := make([]Notification, 0, len(rows))
	for _, row := range rows {
		n := Notification{
			ID:        row.ID,
			Event:     row.Event,
			Actor:     Actor{ID: row.ActorID, FirstName: row.FirstName, LastName: row.LastName, Username: row.Username, Style: row.Style},
			Others:    row.Others,
			PostID:    row.PostID,
			CommentID: row.CommentID,
			CourseID:  row.CourseID,
			UpdatedAt: row.UpdatedAt,
		}
		if row.Preview != "" {
			n.Preview = &row.Preview
		}
		if row.Mode != "" {
			n.Mode = &row.Mode
		}
		if row.CampaignID != nil {
			t := CampaignTextIn(row.Texts, row.Language)
			n.Campaign = &NotificationCampaign{ID: *row.CampaignID, Title: t.Title, Text: t.Text, Link: row.Link, ImageURL: m.media.URLOrNil(ctx, row.Image)}
		}
		if row.Avatar != nil {
			url, err := m.media.URLOf(ctx, *row.Avatar)
			if err != nil {
				slog.WarnContext(ctx, "build avatar url", slog.Any("error", err))
			} else {
				n.Actor.AvatarURL = &url
			}
		}
		items = append(items, n)
	}
	return items, next, nil
}

func (m Module) removeNotification(ctx context.Context, userID, id uuid.UUID) error {
	if err := m.notifications.delete(ctx, userID, id); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

func (m Module) removeNotifications(ctx context.Context, userID uuid.UUID) error {
	return m.notifications.deleteAll(ctx, userID)
}
