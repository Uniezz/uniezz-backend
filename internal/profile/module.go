// Package profile owns what a student shows about themselves: names, avatar,
// bio, interests, study programmes and who may see them. Every field is editable by the student; USOS only prefills
// the profile when the account is created. Deleting the profile deletes the whole account.
package profile

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/telegram"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	resumeDeletionsEvery   = time.Hour
	deleteAccountTimeout   = 5 * time.Minute
	deleteAccountAttempts  = 10
	resumeDeletionsTimeout = time.Minute
)

var (
	_ mediaService  = media.Module{}
	_ rewardService = rewards.Module{}
	_ announcer     = telegram.Thread{}
	_ notifier      = push.Module{}
	_ translator    = translate.Client{}
)

type translator interface {
	Enabled() bool
	Translate(ctx context.Context, texts []string, source string, target translate.Language) ([]string, string, error)
}

type mediaService interface {
	Claim(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	URLOf(ctx context.Context, ref media.Ref) (string, error)
	URLOrNil(ctx context.Context, ref *media.Ref) *string
	MarkDeleting(ctx context.Context, mediaID uuid.UUID) error
	Delete(ctx context.Context, mediaID uuid.UUID) error
	Import(ctx context.Context, ownerUserID uuid.UUID, kind media.Kind, sourceURL string) (uuid.UUID, error)
	ForgetUser(ctx context.Context, userID uuid.UUID) error
	CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	IsPendingGIF(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) (bool, error)
}

type rewardService interface {
	Grant(ctx context.Context, userID uuid.UUID, reason rewards.Reason, refID, actorID *uuid.UUID) (int, error)
	Balance(ctx context.Context, userID uuid.UUID) (int, error)
	GiftItem(ctx context.Context, giverID, receiverID, itemID uuid.UUID, price int) (*rewards.ShopItem, int, error)
	MayUseGIFAvatar(ctx context.Context, userID uuid.UUID) (bool, error)
}

type notifier interface {
	Notify(ctx context.Context, args push.SendArgs) error
}

type announcer interface {
	Send(ctx context.Context, text string) error
}

// UserForgetter deletes or anonymises what one student left in another module, before
// their account row is deleted.
type UserForgetter interface {
	ForgetUser(ctx context.Context, userID uuid.UUID) error
}

// GroupJoiner puts an onboarded student into the group chats that fit them; with a programme
// id, only into that programme's group, even one they left before.
type GroupJoiner interface {
	JoinAutoGroups(ctx context.Context, userID uuid.UUID, programmeID *uuid.UUID) error
}

type ConnectionPreferencesChange struct {
	BirthDate        *string
	BirthDatePresent bool
	OpenTo           *[]string
	Intent           *string
}

type connectionService interface {
	UpdateConnectionPreferences(ctx context.Context, userID uuid.UUID, change ConnectionPreferencesChange) (int, error)
}

type Module struct {
	tx           database.Transactor
	profiles     *profileRepository
	follows      *followRepository
	connections  connectionService
	programmes   *programmeRepository
	translations *translationRepository
	media        mediaService
	forgetters   []UserForgetter
	rewards      rewardService
	newcomers    announcer
	groups       GroupJoiner
	push         notifier
	translator   translator
	jobs         *jobs.Runner
	now          func() time.Time
}

func New(pool *pgxpool.Pool, mediaModule mediaService, forgetters []UserForgetter, rewardsModule rewardService, newcomers announcer, groups GroupJoiner, pushModule notifier, translator translator, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:           db,
		profiles:     newProfileRepository(db),
		follows:      newFollowRepository(db),
		programmes:   newProgrammeRepository(db),
		translations: newTranslationRepository(db),
		media:        mediaModule,
		forgetters:   forgetters,
		rewards:      rewardsModule,
		newcomers:    newcomers,
		groups:       groups,
		push:         pushModule,
		translator:   translator,
		jobs:         runner,
		now:          time.Now,
	}

	if err := jobs.Register(runner, m.importAvatar, jobs.Options{Timeout: 30 * time.Second, MaxAttempts: 5}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Register(runner, m.deleteAccountTask, jobs.Options{Timeout: deleteAccountTimeout, MaxAttempts: deleteAccountAttempts}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Register(runner, m.resumeDeletions, jobs.Options{Timeout: resumeDeletionsTimeout, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Register(runner, m.announceNewcomer, jobs.Options{Timeout: announceNewcomerTimeout, MaxAttempts: announceNewcomerAttempts}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Register(runner, m.announceVerified, jobs.Options{Timeout: announceNewcomerTimeout, MaxAttempts: announceNewcomerAttempts}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Register(runner, m.announceLeaver, jobs.Options{Timeout: announceNewcomerTimeout, MaxAttempts: announceNewcomerAttempts}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Schedule(runner, "profile-resume-deletions", ResumeDeletionsArgs{}, resumeDeletionsEvery); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Register(runner, m.translateBio, jobs.Options{Timeout: translateTimeout, MaxAttempts: translateMaxAttempts}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Register(runner, m.translatePending, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	if err := jobs.Schedule(runner, "profile-translate-pending", TranslatePendingArgs{}, translatePendingEvery); err != nil {
		return Module{}, fmt.Errorf("profile: %w", err)
	}
	return m, nil
}

func (m *Module) SetConnectionsService(service connectionService) {
	m.connections = service
}

func (m Module) ResetUsername(ctx context.Context, userID uuid.UUID) error {
	return m.profiles.resetUsername(ctx, userID)
}

func (m Module) Register(api huma.API) {
	profiles := &profileHandler{profile: m}
	programmes := &programmeHandler{profile: m}
	public := &publicProfileHandler{profile: m}
	follows := &followHandler{profile: m}

	huma.Register(api, getMeOperation, profiles.getMe)
	huma.Register(api, updateMeOperation, profiles.updateMe)
	huma.Register(api, deleteMeOperation, profiles.deleteMe)
	huma.Register(api, completeOnboardingOperation, profiles.completeOnboarding)
	huma.Register(api, completeOnboardingPostOperation, profiles.completeOnboarding)
	huma.Register(api, deleteAvatarOperation, profiles.deleteAvatar)
	huma.Register(api, reorderProfilePhotosOperation, profiles.reorderProfilePhotos)
	huma.Register(api, listProfilePhotosOperation, profiles.listProfilePhotos)
	huma.Register(api, addProfilePhotoOperation, profiles.addProfilePhoto)
	huma.Register(api, deleteProfilePhotoOperation, profiles.deleteProfilePhoto)
	huma.Register(api, deleteBannerOperation, profiles.deleteBanner)
	huma.Register(api, listProgrammesOperation, programmes.listProgrammes)
	huma.Register(api, createProgrammeOperation, programmes.createProgramme)
	huma.Register(api, replaceProgrammeOperation, programmes.replaceProgramme)
	huma.Register(api, deleteProgrammeOperation, programmes.deleteProgramme)
	huma.Register(api, listProfilesOperation, public.listProfiles)
	huma.Register(api, countProfilesOperation, public.countProfiles)
	huma.Register(api, getProfileOperation, public.getProfile)
	huma.Register(api, followProfileOperation, follows.follow)
	huma.Register(api, unfollowProfileOperation, follows.unfollow)

	gifts := &giftHandler{profile: m}
	huma.Register(api, giftShopItemOperation, gifts.giftShopItem)
	huma.Register(api, listMyFollowersOperation, follows.listMyFollowers)
	huma.Register(api, listMyFollowingOperation, follows.listMyFollowing)
	huma.Register(api, listProfileFollowersOperation, follows.listProfileFollowers)
	huma.Register(api, listProfileFollowingOperation, follows.listProfileFollowing)
}
