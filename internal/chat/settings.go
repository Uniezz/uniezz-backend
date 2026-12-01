package chat

import (
	"context"

	"github.com/google/uuid"
)

type settingsChange struct {
	WhoCanMessage   *WhoCanMessage
	LastSeenVisible *bool
}

func (c settingsChange) fields() settingsFields {
	return settingsFields(c)
}

func (w WhoCanMessage) valid() bool {
	return w == WhoEveryone || w == WhoUniversity || w == WhoMatches
}

func (m Module) getSettings(ctx context.Context, userID uuid.UUID) (*Settings, error) {
	row, err := m.settings.get(ctx, userID, WhoEveryone)
	if err != nil {
		return nil, err
	}
	return &Settings{WhoCanMessage: row.WhoCanMessage, LastSeenVisible: row.LastSeenVisible}, nil
}

func (m Module) updateSettings(ctx context.Context, userID uuid.UUID, c settingsChange) (*Settings, error) {
	if c.WhoCanMessage != nil && !c.WhoCanMessage.valid() {
		return nil, ErrInvalidInput
	}
	if c.WhoCanMessage != nil || c.LastSeenVisible != nil {
		if err := m.settings.update(ctx, userID, c.fields(), WhoEveryone); err != nil {
			return nil, err
		}
	}
	return m.getSettings(ctx, userID)
}
