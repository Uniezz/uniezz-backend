package chat

import (
	"context"

	"github.com/google/uuid"
)

const reportTargetGroup = "group"

func (m Module) ReportTarget(ctx context.Context, reporterID uuid.UUID, targetType string, id uuid.UUID) (uuid.UUID, map[string]any, error) {
	if targetType == reportTargetGroup {
		return m.reportGroup(ctx, reporterID, id)
	}
	return m.reportMessage(ctx, reporterID, id)
}

func (m Module) reportMessage(ctx context.Context, reporterID, messageID uuid.UUID) (uuid.UUID, map[string]any, error) {
	row, err := m.messages.getVisible(ctx, reporterID, messageID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	if row.Kind != MessageText || row.DeletedAt != nil || row.SenderID == nil {
		return uuid.Nil, nil, ErrNotFound
	}

	mediaIDs, err := m.messages.mediaIDs(ctx, row.ID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	body := ""
	if row.Body != nil {
		body = *row.Body
	}
	return *row.SenderID, map[string]any{"text": body, "kind": row.Kind, "attachments": len(mediaIDs)}, nil
}

func (m Module) reportGroup(ctx context.Context, reporterID, conversationID uuid.UUID) (uuid.UUID, map[string]any, error) {
	group, err := m.getConversation(ctx, reporterID, conversationID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	if group.Kind != KindGroup {
		return uuid.Nil, nil, ErrNotFound
	}
	ownerID, err := m.members.owner(ctx, conversationID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	return ownerID, map[string]any{"name": group.Name, "description": group.Description, "avatarUrl": group.AvatarURL}, nil
}
