package chat

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type groupProfileChange struct {
	ConversationID uuid.UUID
	Name           *string
	Description    *string
	AvatarMediaID  *uuid.UUID
}

func (m Module) updateGroup(ctx context.Context, userID uuid.UUID, c groupProfileChange) (*Conversation, error) {
	var name, description *string
	if c.Name != nil {
		clean, err := cleanName(*c.Name)
		if err != nil {
			return nil, err
		}
		name = &clean
	}
	if c.Description != nil {
		clean, err := cleanDescription(*c.Description)
		if err != nil {
			return nil, err
		}
		description = clean
	}
	checked, err := m.checkGroupAvatar(ctx, userID, c.ConversationID, c.AvatarMediaID)
	if err != nil {
		return nil, err
	}

	var released []uuid.UUID
	var notes []notification
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		locked, profile, err := m.lockGroupAsOwner(ctx, userID, c.ConversationID)
		if err != nil {
			return err
		}

		var written []*messageRow
		if name != nil && (locked.Name == nil || *locked.Name != *name) {
			if err := allowedText("name", *name); err != nil {
				return err
			}
			if err := m.conversations.rename(ctx, c.ConversationID, *name); err != nil {
				return err
			}
			renamed, err := m.writeSystemMessage(ctx, c.ConversationID, userID, systemRenamed, map[string]any{"name": *name}, nil)
			if err != nil {
				return err
			}
			written = append(written, renamed)
		}

		if c.Description != nil && !equalText(profile.Description, description) {
			event, params := systemDescriptionRemoved, map[string]any{}
			if description != nil {
				if err := allowedText("description", *description); err != nil {
					return err
				}
				event, params = systemDescriptionChanged, map[string]any{"description": *description}
			}
			if err := m.conversations.setDescription(ctx, c.ConversationID, description); err != nil {
				return err
			}
			changed, err := m.writeSystemMessage(ctx, c.ConversationID, userID, event, params, nil)
			if err != nil {
				return err
			}
			written = append(written, changed)
		}

		if c.AvatarMediaID != nil && !equalID(profile.AvatarMediaID, c.AvatarMediaID) {
			if !checked {
				return ErrInvalidAvatar
			}
			if err := m.media.MarkReady(ctx, *c.AvatarMediaID, userID, media.KindGroupAvatar); err != nil {
				return avatarError(err)
			}
			released, err = m.replaceGroupAvatar(ctx, c.ConversationID, profile.AvatarMediaID, c.AvatarMediaID)
			if err != nil {
				return err
			}
			changed, err := m.writeSystemMessage(ctx, c.ConversationID, userID, systemAvatarChanged, map[string]any{}, nil)
			if err != nil {
				return err
			}
			written = append(written, changed)
		}

		if len(written) == 0 {
			return nil
		}
		notes, err = m.membershipNotifications(ctx, c.ConversationID, userID, written...)
		return err
	})
	if err != nil {
		return nil, err
	}

	m.publish(ctx, notes)
	m.releaseMedia(ctx, released)
	return m.getConversation(ctx, userID, c.ConversationID)
}

func (m Module) removeGroupAvatar(ctx context.Context, userID, conversationID uuid.UUID) error {
	var released []uuid.UUID
	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		_, profile, err := m.lockGroupAsOwner(ctx, userID, conversationID)
		if err != nil {
			return err
		}
		if profile.AvatarMediaID == nil {
			return nil
		}

		released, err = m.replaceGroupAvatar(ctx, conversationID, profile.AvatarMediaID, nil)
		if err != nil {
			return err
		}
		removed, err := m.writeSystemMessage(ctx, conversationID, userID, systemAvatarRemoved, map[string]any{}, nil)
		if err != nil {
			return err
		}
		notes, err = m.membershipNotifications(ctx, conversationID, userID, removed)
		return err
	})
	if err != nil {
		return err
	}

	m.publish(ctx, notes)
	m.releaseMedia(ctx, released)
	return nil
}

func (m Module) checkGroupAvatar(ctx context.Context, userID, conversationID uuid.UUID, mediaID *uuid.UUID) (bool, error) {
	if mediaID == nil {
		return false, nil
	}
	profile, err := m.conversations.groupProfile(ctx, conversationID)
	if err != nil {
		return false, err
	}
	if equalID(profile.AvatarMediaID, mediaID) {
		return false, nil
	}
	if err := m.media.CheckUpload(ctx, *mediaID, userID, media.KindGroupAvatar); err != nil {
		return false, avatarError(err)
	}
	return true, nil
}

func (m Module) lockGroupAsOwner(ctx context.Context, userID, conversationID uuid.UUID) (*lockedRow, *groupProfileRow, error) {
	locked, err := m.conversations.lockAsMember(ctx, conversationID, userID)
	if err != nil {
		return nil, nil, err
	}
	a, err := m.conversations.access(ctx, userID, conversationID)
	if err != nil {
		return nil, nil, err
	}
	if err := a.groupOnly(); err != nil {
		return nil, nil, err
	}
	if err := a.ownerOnly(); err != nil {
		return nil, nil, err
	}
	profile, err := m.conversations.groupProfile(ctx, conversationID)
	if err != nil {
		return nil, nil, err
	}
	return locked, profile, nil
}

func (m Module) replaceGroupAvatar(ctx context.Context, conversationID uuid.UUID, previous, next *uuid.UUID) ([]uuid.UUID, error) {
	if err := m.conversations.setAvatar(ctx, conversationID, next); err != nil {
		return nil, err
	}
	if previous == nil {
		return nil, nil
	}
	released := []uuid.UUID{*previous}
	if err := m.media.MarkDeletingMany(ctx, released); err != nil {
		return nil, err
	}
	return released, nil
}

func avatarError(err error) error {
	if errors.Is(err, media.ErrNotFound) || errors.Is(err, media.ErrUploadMismatch) {
		return errors.Join(ErrInvalidAvatar, err)
	}
	return err
}

func equalText(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func equalID(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}
