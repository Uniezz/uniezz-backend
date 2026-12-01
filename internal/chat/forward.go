package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

func (m Module) forwardContent(ctx context.Context, senderID uuid.UUID, in *sendInput) error {
	source, err := m.messages.getVisible(ctx, senderID, *in.ForwardOfID)
	if err != nil {
		return err
	}
	if source.DeletedAt != nil {
		return ErrNotFound
	}

	in.Kind = source.Kind
	in.Payload = source.Payload
	in.Body = ""
	if source.Body != nil {
		in.Body = *source.Body
	}
	in.ForwardSender = source.ForwardSender
	if in.ForwardSender == nil {
		in.ForwardSender = source.SenderID
	}

	switch source.Kind {
	case MessageText:
		ids, err := m.messages.mediaIDs(ctx, source.ID)
		if err != nil {
			return err
		}
		if in.MediaIDs, err = m.copyMedia(ctx, senderID, ids); err != nil {
			return err
		}
		if !in.NoPreview {
			in.Link = firstLink(in.Body)
		}
		return nil
	case MessagePost:
		return nil
	case MessageLocation:
		var p locationPayload
		if err := json.Unmarshal(source.Payload, &p); err != nil {
			return fmt.Errorf("decode location: %w", err)
		}
		p.Live = nil
		if in.Payload, err = json.Marshal(p); err != nil {
			return fmt.Errorf("encode location: %w", err)
		}
		in.Body = p.body()
		return nil
	}
	return ErrInvalidInput
}

func (m Module) copyMedia(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	copies := make([]uuid.UUID, len(ids))
	g, ctx := errgroup.WithContext(ctx)
	for i, id := range ids {
		g.Go(func() error {
			copied, err := m.media.Copy(ctx, id, ownerID, media.KindChat)
			if errors.Is(err, media.ErrNotFound) {
				return ErrNotFound
			}
			copies[i] = copied
			return err
		})
	}
	return copies, g.Wait()
}

func (m Module) forwardViews(ctx context.Context, viewerID uuid.UUID, rows []messageRow) (map[uuid.UUID]*Forward, error) {
	forwards := map[uuid.UUID]*Forward{}
	var senderIDs []uuid.UUID
	for _, row := range rows {
		if row.ForwardOfID == nil && row.ForwardSender == nil {
			continue
		}
		forwards[row.ID] = &Forward{}
		if row.ForwardSender != nil {
			senderIDs = append(senderIDs, *row.ForwardSender)
		}
	}
	if len(senderIDs) == 0 || viewerID == uuid.Nil {
		return forwards, nil
	}

	hidden, err := m.students.listBlocked(ctx, viewerID, senderIDs)
	if err != nil {
		return nil, err
	}
	students, err := m.studentMap(ctx, senderIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		f, ok := forwards[row.ID]
		if !ok {
			continue
		}
		f.Available = true
		if row.ForwardSender == nil || hidden[*row.ForwardSender] {
			continue
		}
		if s, ok := students[*row.ForwardSender]; ok {
			f.Sender = &s
		}
	}
	return forwards, nil
}
