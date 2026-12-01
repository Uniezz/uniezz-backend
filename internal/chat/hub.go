package chat

import (
	"context"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/telemetry"
	"github.com/google/uuid"
)

const (
	streamsPerUser    = 5
	streamsPerProcess = 5000
	streamQueueSize   = 256
	maxReconnectDelay = 5 * time.Second
	typingEvery       = 3 * time.Second
	typingSweepSize   = 10000
)

type subscriber struct {
	userID    uuid.UUID
	sessionID uuid.UUID
	events    chan []byte
	done      chan struct{}
	once      sync.Once
	openedAt  time.Time
	online    bool
}

type typingKey struct {
	userID         uuid.UUID
	conversationID uuid.UUID
}

func (s *subscriber) close() {
	s.once.Do(func() { close(s.done) })
}

type hub struct {
	mu          sync.Mutex
	users       map[uuid.UUID][]*subscriber
	lingering   map[uuid.UUID]bool
	typing      map[typingKey]time.Time
	total       int
	draining    bool
	perUser     int
	maxTotal    int
	queueSize   int
	now         func() time.Time
	reconnectIn func() time.Duration
}

func newHub() *hub {
	return &hub{
		users:     map[uuid.UUID][]*subscriber{},
		lingering: map[uuid.UUID]bool{},
		typing:    map[typingKey]time.Time{},
		perUser:   streamsPerUser,
		maxTotal:  streamsPerProcess,
		queueSize: streamQueueSize,
		now:       time.Now,
		reconnectIn: func() time.Duration {
			return time.Duration(rand.Int64N(int64(maxReconnectDelay) + 1))
		},
	}
}

func (h *hub) subscribe(userID, sessionID uuid.UUID) (*subscriber, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.draining {
		return nil, ErrDraining
	}
	if h.total >= h.maxTotal {
		return nil, ErrTooManyStreams
	}
	s := &subscriber{
		userID:    userID,
		sessionID: sessionID,
		events:    make(chan []byte, h.queueSize),
		done:      make(chan struct{}),
		openedAt:  h.now(),
	}
	open := h.users[userID]
	s.online = len(open) == 0 && !h.lingering[userID]
	delete(h.lingering, userID)
	if len(open) >= h.perUser {
		open[0].close()
		h.total--
		open = slices.Clone(open[1:])
	}
	h.users[userID] = append(open, s)
	h.total++
	telemetry.RecordGauge(context.Background(), "chat.streams.open", float64(h.total))
	return s, nil
}

func (h *hub) unsubscribe(s *subscriber) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	s.close()
	open := h.users[s.userID]
	i := slices.Index(open, s)
	if i < 0 {
		return false
	}
	open = slices.Delete(slices.Clone(open), i, i+1)
	last := len(open) == 0
	if last {
		delete(h.users, s.userID)
		h.lingering[s.userID] = true
	} else {
		h.users[s.userID] = open
	}
	h.total--
	telemetry.RecordGauge(context.Background(), "chat.streams.open", float64(h.total))
	return last
}

func (h *hub) settle(userID uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.lingering[userID] || len(h.users[userID]) > 0 {
		return false
	}
	delete(h.lingering, userID)
	return true
}

func (h *hub) online(userID uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.users[userID]) > 0 || h.lingering[userID]
}

func (h *hub) onlineUsers() []uuid.UUID {
	h.mu.Lock()
	defer h.mu.Unlock()

	ids := make([]uuid.UUID, 0, len(h.users)+len(h.lingering))
	for id := range h.users {
		ids = append(ids, id)
	}
	for id := range h.lingering {
		ids = append(ids, id)
	}
	return ids
}

func (h *hub) allowTyping(userID, conversationID uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := h.now()
	key := typingKey{userID: userID, conversationID: conversationID}
	if last, ok := h.typing[key]; ok && now.Sub(last) < typingEvery {
		return false
	}
	if len(h.typing) >= typingSweepSize {
		for k, at := range h.typing {
			if now.Sub(at) >= typingEvery {
				delete(h.typing, k)
			}
		}
	}
	h.typing[key] = now
	return true
}

func (h *hub) publishEphemeral(userIDs []uuid.UUID, frame []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, userID := range userIDs {
		for _, s := range h.users[userID] {
			// Typing and presence are dropped, not queued, so they never fill a queue and close the stream the way a lost message must.
			if len(s.events) >= h.queueSize/2 {
				continue
			}
			select {
			case <-s.done:
			case s.events <- frame:
			default:
			}
		}
	}
}

func (h *hub) publish(userIDs []uuid.UUID, frame []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	var delivered, overflowed int64
	for _, userID := range userIDs {
		for _, s := range h.users[userID] {
			select {
			case <-s.done:
			case s.events <- frame:
				delivered++
			default:
				s.close()
				overflowed++
			}
		}
	}
	if delivered > 0 {
		telemetry.RecordCount(context.Background(), "chat.events.published", delivered)
	}
	if overflowed > 0 {
		telemetry.RecordCount(context.Background(), "chat.streams.overflowed", overflowed)
	}
}

func (h *hub) drain(reconnectFrame func(after time.Duration) []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.draining = true
	var drained int64
	for _, open := range h.users {
		for _, s := range open {
			select {
			case s.events <- reconnectFrame(h.reconnectIn()):
			default:
			}
			s.close()
			drained++
		}
	}
	telemetry.RecordCount(context.Background(), "chat.streams.drained", drained)
}

func (h *hub) open() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total
}
