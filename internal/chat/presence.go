package chat

import (
	"context"
	"log/slog"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/telemetry"
	"github.com/google/uuid"
)

const (
	presenceGrace   = 30 * time.Second
	presenceTimeout = 10 * time.Second
)

func (m Module) announceOnline(ctx context.Context, userID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), presenceTimeout)
	defer cancel()
	m.publishPresence(ctx, presenceEvent{UserID: userID, Online: true})
}

func (m Module) leaveOnline(userID uuid.UUID) {
	time.AfterFunc(m.presenceGrace, func() {
		if !m.hub.settle(userID) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), presenceTimeout)
		defer cancel()
		seenAt, err := m.presence.touch(ctx, []uuid.UUID{userID})
		if err != nil {
			telemetry.ReportError(ctx, "store last seen", err)
			return
		}
		if seenAt.IsZero() {
			return
		}
		m.publishPresence(ctx, presenceEvent{UserID: userID, LastSeenAt: &seenAt})
	})
}

func (m Module) publishPresence(ctx context.Context, event presenceEvent) {
	watchers, err := m.presence.listWatchers(ctx, event.UserID)
	if err != nil {
		slog.WarnContext(ctx, "list presence watchers", slog.Any("error", err))
		return
	}
	if len(watchers) > 0 {
		m.hub.publishEphemeral(watchers, encodeEvent(eventPresenceUpdated, event))
	}
}

func (m Module) flushPresence() {
	users := m.hub.onlineUsers()
	if len(users) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), presenceTimeout)
	defer cancel()
	if _, err := m.presence.touch(ctx, users); err != nil {
		telemetry.ReportError(ctx, "store last seen on shutdown", err, slog.Int("users", len(users)))
	}
}

func (m Module) presenceViews(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]*Presence, error) {
	views := make(map[uuid.UUID]*Presence, len(userIDs))
	if len(userIDs) == 0 {
		return views, nil
	}
	rows, err := m.presence.listLastSeen(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		p := &Presence{}
		if row.Visible {
			p.Online = m.hub.online(row.UserID)
			if !p.Online {
				p.LastSeenAt = row.SeenAt
			}
		}
		views[row.UserID] = p
	}
	return views, nil
}
