package chat

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

const replySnippetLength = 100

func (m Module) checkReply(ctx context.Context, senderID uuid.UUID, in sendInput) error {
	if in.ReplyToID == nil {
		return nil
	}
	original, err := m.messages.getVisible(ctx, senderID, *in.ReplyToID)
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidInput
	}
	if err != nil {
		return err
	}
	if original.ConversationID != in.ConversationID || original.DeletedAt != nil || original.Kind == MessageSystem {
		return ErrInvalidInput
	}
	return nil
}

func (m Module) replyViews(ctx context.Context, viewerID uuid.UUID, rows []messageRow) (map[uuid.UUID]*ReplyPreview, error) {
	replies := map[uuid.UUID]*ReplyPreview{}
	var ids []uuid.UUID
	for _, row := range rows {
		if row.ReplyToID == nil || row.DeletedAt != nil {
			continue
		}
		replies[row.ID] = &ReplyPreview{ID: *row.ReplyToID}
		ids = append(ids, *row.ReplyToID)
	}
	if len(ids) == 0 || viewerID == uuid.Nil {
		return replies, nil
	}

	originals, err := m.messages.getManyVisible(ctx, viewerID, ids)
	if err != nil {
		return nil, err
	}
	senderIDs := make([]uuid.UUID, 0, len(originals))
	for _, o := range originals {
		if o.SenderID != nil {
			senderIDs = append(senderIDs, *o.SenderID)
		}
	}
	students, err := m.studentMap(ctx, senderIDs)
	if err != nil {
		return nil, err
	}

	previews := make(map[uuid.UUID]ReplyPreview, len(originals))
	for _, o := range originals {
		if o.DeletedAt != nil {
			continue
		}
		sender := studentOf(students, o.SenderID)
		kind := o.Kind
		previews[o.ID] = ReplyPreview{ID: o.ID, Available: true, Sender: &sender, Kind: &kind, Body: snippet(o.Body)}
	}
	for id, reply := range replies {
		if p, ok := previews[reply.ID]; ok {
			replies[id] = &p
		}
	}
	return replies, nil
}

func snippet(body *string) *string {
	if body == nil {
		return nil
	}
	runes := []rune(*body)
	if len(runes) <= replySnippetLength {
		return body
	}
	s := string(runes[:replySnippetLength])
	return &s
}
