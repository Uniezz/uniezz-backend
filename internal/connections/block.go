package connections

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
)

func (m Module) block(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	if blockerID == blockedID {
		return ErrInvalidInput
	}
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.blocks.insert(ctx, blockerID, blockedID); err != nil {
			return err
		}
		return m.profiles.RemoveFollowsBetween(ctx, blockerID, blockedID)
	})
}

func (m Module) unblock(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	return m.blocks.delete(ctx, blockerID, blockedID)
}

type blockedUserQuery struct {
	BlockerID uuid.UUID
	Cursor    string
	Limit     int
}

func (m Module) listBlocked(ctx context.Context, q blockedUserQuery) ([]BlockedStudent, *string, error) {
	var after *blockCursor
	if q.Cursor != "" {
		var cursor blockCursor
		if err := httpapi.DecodeCursor(q.Cursor, &cursor); err != nil {
			return nil, nil, err
		}
		after = &cursor
	}

	rows, err := m.blocks.list(ctx, q.BlockerID, after, q.Limit+1)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last blockedUserRow) any {
		return blockCursor{CreatedAt: last.BlockedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}

	userIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		userIDs = append(userIDs, row.ID)
	}
	summaries, err := m.profiles.Summaries(ctx, userIDs)
	if err != nil {
		return nil, nil, err
	}

	items := make([]BlockedStudent, 0, len(rows))
	for _, row := range rows {
		summary, ok := summaries[row.ID]
		if !ok {
			continue
		}
		items = append(items, BlockedStudent{
			ID:           summary.ID,
			FirstName:    summary.FirstName,
			LastName:     summary.LastName,
			UniversityID: summary.UniversityID,
			AvatarURL:    summary.AvatarURL,
			Style:        summary.Style,
			BlockedAt:    row.BlockedAt,
		})
	}
	return items, next, nil
}
