package meetups

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
)

type RequestStatus string

const (
	RequestPending RequestStatus = "pending"
	RequestRefused RequestStatus = "refused"
)

type requestQuery struct {
	AuthorID uuid.UUID
	MeetupID uuid.UUID
	Cursor   string
	Limit    int
}

func (m Module) listRequests(ctx context.Context, q requestQuery) ([]MeetupJoinRequest, *string, error) {
	f := requestFilter{AuthorID: q.AuthorID, MeetupID: q.MeetupID, Limit: q.Limit + 1}
	if q.Cursor != "" {
		var after requestCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return nil, nil, err
		}
		f.After = &after
	}

	row, err := m.meetups.get(ctx, q.AuthorID, q.MeetupID)
	if err != nil {
		return nil, nil, err
	}
	if row.AuthorID != q.AuthorID {
		return nil, nil, ErrNotFound
	}
	if row.closed(m.now()) {
		return []MeetupJoinRequest{}, nil, nil
	}
	rows, err := m.requests.list(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last requestRow) any {
		return requestCursor{CreatedAt: last.CreatedAt, UserID: last.UserID}
	})
	if err != nil {
		return nil, nil, err
	}

	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	summaries, err := m.profiles.Summaries(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	items := make([]MeetupJoinRequest, 0, len(rows))
	for _, r := range rows {
		items = append(items, MeetupJoinRequest{Student: summaryOf(summaries, r.UserID), CreatedAt: r.CreatedAt})
	}
	return items, next, nil
}

func (m Module) declineRequest(ctx context.Context, authorID, id, userID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.lockOwn(ctx, authorID, id); err != nil {
			return err
		}
		return m.requests.decline(ctx, id, userID)
	})
}

func (m Module) lockOwn(ctx context.Context, authorID, id uuid.UUID) error {
	owner, err := m.meetups.lock(ctx, id)
	if err != nil {
		return err
	}
	if owner != authorID {
		return ErrNotFound
	}
	return nil
}
