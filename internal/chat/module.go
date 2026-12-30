// Package chat owns direct and group conversations, message requests between
// students without a Connection, messages with ordering and catch-up
// counters, read positions, typing, presence, and the live event stream.
// Access rules are in access.go and conversation_repository.go; PostgreSQL is
// the only source of truth, and the in-process hub only lowers latency.
package chat

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/safehttp"
	"github.com/Uniezz/uniezz-backend/internal/study"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sendLimit         = 30
	sendWindow        = time.Minute
	groupLimit        = 5
	groupWindow       = time.Hour
	requestLimit      = 20
	requestWindow     = 24 * time.Hour
	reactLimit        = 60
	reactWindow       = time.Minute
	heartbeatInterval = 20 * time.Second
	writeDeadline     = 30 * time.Second
	closeGrace        = 2 * time.Second
	sessionCheckEvery = 5 * time.Minute
	publishTimeout    = 10 * time.Second

	previewUserAgent   = "UniezzLinkPreview/1.0"
	previewFetchTime   = 15 * time.Second
	previewAttempts    = 3
	previewPruneTime   = time.Minute
	previewPruneEvery  = 24 * time.Hour
	previewPruneTrials = 3
	liveFinishTime     = time.Minute
	liveFinishEvery    = 5 * time.Minute
	liveFinishTrials   = 3
	autoJoinTime       = time.Minute
	autoJoinAttempts   = 5
)

var _ mediaService = media.Module{}

type mediaService interface {
	CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkDeletingMany(ctx context.Context, mediaIDs []uuid.UUID) error
	Delete(ctx context.Context, mediaID uuid.UUID) error
	URLOf(ctx context.Context, ref media.Ref) (string, error)
	URLOrNil(ctx context.Context, ref *media.Ref) *string
	Import(ctx context.Context, ownerUserID uuid.UUID, kind media.Kind, sourceURL string) (uuid.UUID, error)
	Copy(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) (uuid.UUID, error)
}

var _ postCards = feed.Module{}

type postCards interface {
	ChatCards(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]feed.ChatCard, error)
}

var _ studyCards = study.Module{}

type studyCards interface {
	CourseCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]study.CourseCard, error)
	NotesCards(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]study.NotesCard, error)
}

var _ rewardService = rewards.Module{}

type rewardService interface {
	Spend(ctx context.Context, userID uuid.UUID, reason rewards.SpendReason, refID *uuid.UUID, price int) error
}

var _ pageFetcher = safehttp.Client{}

type pageFetcher interface {
	Get(ctx context.Context, rawURL string, l safehttp.Limits) (*safehttp.Response, error)
}

var _ notifier = push.Module{}

type notifier interface {
	Notify(ctx context.Context, args push.SendArgs) error
	NotifyRead(ctx context.Context, userID, conversationID uuid.UUID, badge int) error
}

var _ limiter = (*ratelimit.Limiter)(nil)

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx            database.Transactor
	conversations *conversationRepository
	members       *memberRepository
	messages      *messageRepository
	students      *studentRepository
	requests      *requestRepository
	settings      *settingsRepository
	sessions      *sessionRepository
	previews      *linkPreviewRepository
	polls         *pollRepository
	events        *eventRepository
	lives         *liveLocationRepository
	presence      *presenceRepository
	reactions     *reactionRepository
	autoGroups    *autoGroupRepository
	media         mediaService
	posts         postCards
	study         studyCards
	rewards       rewardService
	pages         pageFetcher
	jobs          *jobs.Runner
	push          notifier
	sends         limiter
	groups        limiter
	requestLimit  limiter
	searches      limiter
	reacts        limiter
	hub           *hub
	heartbeat     time.Duration
	sessionCheck  time.Duration
	closeWait     time.Duration
	presenceGrace time.Duration
	now           func() time.Time
}

func New(pool *pgxpool.Pool, mediaModule mediaService, feedModule postCards, studyModule studyCards, rewardsModule rewardService, pushModule notifier, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:            db,
		conversations: newConversationRepository(db),
		members:       newMemberRepository(db),
		messages:      newMessageRepository(db),
		students:      newStudentRepository(db),
		requests:      newRequestRepository(db),
		settings:      newSettingsRepository(db),
		sessions:      newSessionRepository(db),
		previews:      newLinkPreviewRepository(db),
		polls:         newPollRepository(db),
		events:        newEventRepository(db),
		lives:         newLiveLocationRepository(db),
		presence:      newPresenceRepository(db),
		reactions:     newReactionRepository(db),
		autoGroups:    newAutoGroupRepository(db),
		media:         mediaModule,
		posts:         feedModule,
		study:         studyModule,
		rewards:       rewardsModule,
		pages:         safehttp.New(safehttp.Config{UserAgent: previewUserAgent}),
		jobs:          runner,
		push:          pushModule,
		sends:         ratelimit.New(pool, "chat-send", sendLimit, sendWindow),
		groups:        ratelimit.New(pool, "chat-group", groupLimit, groupWindow),
		requestLimit:  ratelimit.New(pool, "chat-request", requestLimit, requestWindow),
		searches:      ratelimit.New(pool, "chat-search", searchLimit, searchWindow),
		reacts:        ratelimit.New(pool, "chat-react", reactLimit, reactWindow),
		hub:           newHub(),
		heartbeat:     heartbeatInterval,
		sessionCheck:  sessionCheckEvery,
		closeWait:     closeGrace,
		presenceGrace: presenceGrace,
		now:           time.Now,
	}

	if err := jobs.Register(runner, m.fetchLinkPreview, jobs.Options{Timeout: previewFetchTime, MaxAttempts: previewAttempts}); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Register(runner, m.pruneLinkPreviews, jobs.Options{Timeout: previewPruneTime, MaxAttempts: previewPruneTrials}); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Schedule(runner, "chat-prune-link-previews", PruneLinkPreviewsArgs{}, previewPruneEvery); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Register(runner, m.finishLiveLocations, jobs.Options{Timeout: liveFinishTime, MaxAttempts: liveFinishTrials}); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Schedule(runner, "chat-finish-live-locations", FinishLiveLocationsArgs{}, liveFinishEvery); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Register(runner, m.joinAutoGroups, jobs.Options{Timeout: autoJoinTime, MaxAttempts: autoJoinAttempts}); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Register(runner, m.joinMeetupChat, jobs.Options{Timeout: autoJoinTime, MaxAttempts: autoJoinAttempts}); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Register(runner, m.leaveMeetupChat, jobs.Options{Timeout: autoJoinTime, MaxAttempts: autoJoinAttempts}); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	if err := jobs.Register(runner, m.archiveMeetupChat, jobs.Options{Timeout: autoJoinTime, MaxAttempts: autoJoinAttempts}); err != nil {
		return Module{}, fmt.Errorf("chat: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	conversations := &conversationHandler{chat: m}
	members := &memberHandler{chat: m}
	messages := &messageHandler{chat: m}
	stream := &streamHandler{chat: m}
	requests := &requestHandler{chat: m}
	settings := &settingsHandler{chat: m}
	polls := &pollHandler{chat: m}
	events := &eventHandler{chat: m}
	locations := &locationHandler{chat: m}
	typing := &typingHandler{chat: m}
	reactions := &reactionHandler{chat: m}

	huma.Register(api, openDirectConversationOperation, conversations.openDirectConversation)
	huma.Register(api, createGroupConversationOperation, conversations.createGroupConversation)
	huma.Register(api, listChatConversationsOperation, conversations.listConversations)
	huma.Register(api, getChatConversationOperation, conversations.getConversation)
	huma.Register(api, updateChatConversationOperation, conversations.updateConversation)
	huma.Register(api, deleteChatConversationAvatarOperation, conversations.deleteConversationAvatar)
	huma.Register(api, updateMyChatConversationOperation, conversations.updateMyConversation)
	huma.Register(api, deleteChatConversationOperation, conversations.deleteConversation)
	huma.Register(api, listChatMembersOperation, members.listMembers)
	huma.Register(api, addChatMembersOperation, members.addMembers)
	huma.Register(api, listChatMemberCandidatesOperation, members.listCandidates)
	huma.Register(api, leaveChatConversationOperation, members.leaveConversation)
	huma.Register(api, removeChatMemberOperation, members.removeMember)
	huma.Register(api, markChatReadOperation, members.markRead)
	huma.Register(api, getChatUnreadOperation, members.getUnread)
	huma.Register(api, listChatMessagesOperation, messages.listMessages)
	huma.Register(api, sendChatMessageOperation, messages.sendMessage)
	huma.Register(api, searchChatMessagesOperation, messages.searchMessages)
	huma.Register(api, getChatMessageOperation, messages.getMessage)
	huma.Register(api, editChatMessageOperation, messages.editMessage)
	huma.Register(api, deleteChatMessageOperation, messages.deleteMessage)
	huma.Register(api, reactToChatMessageOperation, reactions.react)
	huma.Register(api, deleteMyChatReactionOperation, reactions.deleteReaction)
	huma.Register(api, listChatReactionsOperation, reactions.listReactions)
	huma.Register(api, voteChatPollOperation, polls.vote)
	huma.Register(api, closeChatPollOperation, polls.close)
	huma.Register(api, listChatPollVotesOperation, polls.listVotes)
	huma.Register(api, getChatPollVotersOperation, polls.voters)
	huma.Register(api, answerChatEventOperation, events.answer)
	huma.Register(api, deleteMyChatEventAnswerOperation, events.deleteAnswer)
	huma.Register(api, cancelChatEventOperation, events.cancel)
	huma.Register(api, updateChatLocationOperation, locations.update)
	huma.Register(api, stopChatLocationOperation, locations.stop)
	huma.Register(api, sendChatTypingOperation, typing.sendTyping)
	huma.Register(api, openChatStreamOperation, stream.openStream)
	huma.Register(api, listChatRequestsOperation, requests.listRequests)
	huma.Register(api, listChatSuggestionsOperation, requests.listSuggestions)
	huma.Register(api, createChatRequestOperation, requests.createRequest)
	huma.Register(api, acceptChatRequestOperation, requests.acceptRequest)
	huma.Register(api, declineChatRequestOperation, requests.declineRequest)
	huma.Register(api, getMyChatSettingsOperation, settings.getSettings)
	huma.Register(api, updateMyChatSettingsOperation, settings.updateSettings)
}

func (m Module) Drain() {
	m.flushPresence()
	m.hub.drain(reconnectFrame)
}
