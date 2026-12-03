package chat

import (
	"context"
	"errors"
	"slices"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/google/uuid"
)

type Emoji string

const (
	EmojiThumbsUp   Emoji = "👍"
	EmojiThumbsDown Emoji = "👎"
	EmojiHeart      Emoji = "❤️"
	EmojiFire       Emoji = "🔥"
	EmojiLaugh      Emoji = "😂"
	EmojiWow        Emoji = "😮"
	EmojiSad        Emoji = "😢"
	EmojiPray       Emoji = "🙏"
	EmojiClap       Emoji = "👏"
	EmojiParty      Emoji = "🎉"
	EmojiThinking   Emoji = "🤔"
	EmojiHundred    Emoji = "💯"
)

var emojis = []Emoji{EmojiThumbsUp, EmojiThumbsDown, EmojiHeart, EmojiFire, EmojiLaugh, EmojiWow, EmojiSad, EmojiPray, EmojiClap, EmojiParty, EmojiThinking, EmojiHundred}

type reactionChange struct {
	MessageID uuid.UUID
	Emoji     Emoji
}

type reactionQuery struct {
	ViewerID  uuid.UUID
	MessageID uuid.UUID
	Emoji     Emoji
	Cursor    string
	Limit     int
}

func (m Module) reactToMessage(ctx context.Context, userID uuid.UUID, c reactionChange) (*Message, error) {
	if !slices.Contains(emojis, c.Emoji) {
		return nil, ErrInvalidInput
	}

	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.reacts.Allow(ctx, userID.String()); err != nil {
			if errors.Is(err, ratelimit.ErrLimited) {
				return errors.Join(ErrRateLimited, err)
			}
			return err
		}
		row, conversation, _, err := m.lockMessage(ctx, userID, c.MessageID)
		if err != nil {
			return err
		}
		if row.Kind == MessageSystem {
			return ErrInvalidInput
		}
		changed, err := m.reactions.upsert(ctx, c.MessageID, userID, c.Emoji)
		if err != nil || !changed {
			return err
		}
		notes, err = m.touchMessage(ctx, c.MessageID)
		if err != nil {
			return err
		}
		return m.notifyReaction(ctx, userID, row, conversation, notes, c.Emoji)
	})
	if err != nil {
		return nil, err
	}

	m.publish(ctx, notes)
	m.push.Wake()
	return m.getMessage(ctx, userID, c.MessageID)
}

func (m Module) notifyReaction(ctx context.Context, userID uuid.UUID, row *messageRow, conversation *lockedRow, notes []notification, emoji Emoji) error {
	if row.SenderID == nil || *row.SenderID == userID || len(notes) == 0 || !slices.Contains(notes[0].Recipients, *row.SenderID) {
		return nil
	}
	muted, err := m.members.muted(ctx, row.ConversationID, []uuid.UUID{*row.SenderID})
	if err != nil || len(muted) > 0 {
		return err
	}
	return m.push.Notify(ctx, push.SendArgs{
		Event:          push.EventReaction,
		RecipientIDs:   []uuid.UUID{*row.SenderID},
		ActorID:        userID,
		ConversationID: &row.ConversationID,
		MessageID:      &row.ID,
		GroupName:      conversation.Name,
		Preview:        pushPreview(row.Kind, row.Body),
		Emoji:          string(emoji),
	})
}

func (m Module) removeReaction(ctx context.Context, userID, messageID uuid.UUID) error {
	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		removed, err := m.reactions.delete(ctx, messageID, userID)
		if err != nil || !removed {
			return err
		}
		notes, err = m.touchMessage(ctx, messageID)
		return err
	})
	if err != nil {
		return err
	}
	m.publish(ctx, notes)
	return nil
}

func (m Module) listReactions(ctx context.Context, q reactionQuery) ([]Reaction, *string, error) {
	if q.Emoji != "" && !slices.Contains(emojis, q.Emoji) {
		return nil, nil, ErrInvalidInput
	}
	filter := reactionFilter{ViewerID: q.ViewerID, MessageID: q.MessageID, Emoji: q.Emoji, Limit: q.Limit + 1}
	if q.Cursor != "" {
		var after reactionCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return nil, nil, err
		}
		filter.After = &after
	}

	row, err := m.messages.getVisible(ctx, q.ViewerID, q.MessageID)
	if err != nil {
		return nil, nil, err
	}
	a, err := m.conversations.access(ctx, q.ViewerID, row.ConversationID)
	if err != nil {
		return nil, nil, err
	}
	if err := a.viewable(); err != nil {
		return nil, nil, err
	}
	if row.DeletedAt != nil {
		return nil, nil, ErrNotFound
	}

	rows, err := m.reactions.list(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last reactionRow) any {
		return reactionCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	userIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		userIDs = append(userIDs, r.UserID)
	}
	students, err := m.studentMap(ctx, userIDs)
	if err != nil {
		return nil, nil, err
	}

	items := make([]Reaction, 0, len(rows))
	for _, r := range rows {
		items = append(items, Reaction{Student: studentOf(students, &r.UserID), Emoji: r.Emoji, ReactedAt: r.UpdatedAt})
	}
	return items, next, nil
}

func (m Module) reactionViews(ctx context.Context, viewerID uuid.UUID, rows []messageRow) (map[uuid.UUID][]ReactionCount, error) {
	views := map[uuid.UUID][]ReactionCount{}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		if row.DeletedAt == nil {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return views, nil
	}
	counts, err := m.reactions.counts(ctx, ids)
	if err != nil {
		return nil, err
	}
	mine := map[uuid.UUID]Emoji{}
	if viewerID != uuid.Nil {
		if mine, err = m.reactions.emojisOf(ctx, ids, viewerID); err != nil {
			return nil, err
		}
	}
	for _, c := range counts {
		views[c.MessageID] = append(views[c.MessageID], ReactionCount{Emoji: c.Emoji, Count: c.Count, Mine: mine[c.MessageID] == c.Emoji})
	}
	return views, nil
}
