// Package meetups owns the meetups map: pins that students put on the map
// with a goal, a place and a time, and the students who join them.
package meetups

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/chat"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/telegram"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	createLimit  = 10
	createWindow = 24 * time.Hour
)

var (
	_ profileService = profile.Module{}
	_ chatService    = chat.Module{}
	_ announcer      = telegram.Thread{}
	_ limiter        = (*ratelimit.Limiter)(nil)
)

type profileService interface {
	Summaries(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]profile.ProfileSummary, error)
}

type chatService interface {
	JoinMeetupChat(ctx context.Context, meetupID uuid.UUID, name string, userID uuid.UUID) error
	LeaveMeetupChat(ctx context.Context, meetupID, userID uuid.UUID) error
	MeetupChat(ctx context.Context, meetupID uuid.UUID) (*uuid.UUID, error)
}

type announcer interface {
	Send(ctx context.Context, text string) error
}

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx           database.Transactor
	meetups      *meetupRepository
	participants *participantRepository
	profiles     profileService
	chat         chatService
	moderators   announcer
	limiter      limiter
	jobs         *jobs.Runner
	now          func() time.Time
}

func New(pool *pgxpool.Pool, profiles profileService, chatModule chatService, moderators announcer, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:           db,
		meetups:      newMeetupRepository(db),
		participants: newParticipantRepository(db),
		profiles:     profiles,
		chat:         chatModule,
		moderators:   moderators,
		limiter:      ratelimit.New(pool, "meetup-create", createLimit, createWindow),
		jobs:         runner,
		now:          time.Now,
	}

	if err := jobs.Register(runner, m.announceMeetup, jobs.Options{Timeout: announceTimeout, MaxAttempts: announceAttempts}); err != nil {
		return Module{}, fmt.Errorf("meetups: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	meetups := &meetupHandler{meetups: m}
	participation := &participationHandler{meetups: m}

	huma.Register(api, createMeetupOperation, meetups.createMeetup)
	huma.Register(api, createOfficialMeetupOperation, meetups.createOfficialMeetup)
	huma.Register(api, listMeetupsOperation, meetups.listMeetups)
	huma.Register(api, getMeetupOperation, meetups.getMeetup)
	huma.Register(api, cancelMyMeetupOperation, meetups.cancelMyMeetup)
	huma.Register(api, joinMeetupOperation, participation.joinMeetup)
	huma.Register(api, leaveMeetupOperation, participation.leaveMeetup)
}
