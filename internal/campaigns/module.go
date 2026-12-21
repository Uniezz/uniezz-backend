// Package campaigns owns the push and email campaigns admins send to students, with who got and opened them, and the single push that brings back a student who did nothing after onboarding.
package campaigns

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	startEvery = time.Minute
	nudgeEvery = time.Hour
)

var _ pushService = push.Module{}

type pushService interface {
	Notify(ctx context.Context, args push.SendArgs) error
	NotifyCampaign(ctx context.Context, c push.Campaign, userIDs []uuid.UUID) ([]uuid.UUID, error)
	TestCampaign(ctx context.Context, c push.Campaign, userID uuid.UUID) error
	SetEmailNews(ctx context.Context, userID uuid.UUID, on bool) error
}

var _ mailer = (*mail.CampaignSender)(nil)

type mailer interface {
	Enabled() bool
	SendBatch(ctx context.Context, emails []mail.CampaignEmail, key string) error
	ParseWebhook(payload []byte, signature mail.WebhookSignature) (mail.WebhookEvent, error)
}

var _ mediaService = media.Module{}

type mediaService interface {
	CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkDeletingMany(ctx context.Context, mediaIDs []uuid.UUID) error
	URLOrNil(ctx context.Context, ref *media.Ref) *string
}

type Module struct {
	tx         database.Transactor
	campaigns  *campaignRepository
	deliveries *deliveryRepository
	nudges     *nudgeRepository
	push       pushService
	mail       mailer
	media      mediaService
	jobs       *jobs.Runner
	webURL     string
	apiURL     string
}

func New(pool *pgxpool.Pool, cfg *config.Config, pushModule pushService, mailModule mailer, mediaModule mediaService, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:         db,
		campaigns:  newCampaignRepository(db),
		deliveries: newDeliveryRepository(db),
		nudges:     newNudgeRepository(db),
		push:       pushModule,
		mail:       mailModule,
		media:      mediaModule,
		jobs:       runner,
		webURL:     cfg.AppWebURL,
		apiURL:     cfg.BackendPublicURL,
	}

	if err := jobs.Register(runner, m.startDue, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("campaigns: %w", err)
	}
	if err := jobs.Register(runner, m.sendBatch, jobs.Options{Timeout: time.Minute, MaxAttempts: 5}); err != nil {
		return Module{}, fmt.Errorf("campaigns: %w", err)
	}
	if err := jobs.Register(runner, m.nudge, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("campaigns: %w", err)
	}
	if err := jobs.Schedule(runner, "campaigns-start", StartDueArgs{}, startEvery); err != nil {
		return Module{}, fmt.Errorf("campaigns: %w", err)
	}
	if err := jobs.Schedule(runner, "campaigns-nudge", NudgeArgs{}, nudgeEvery); err != nil {
		return Module{}, fmt.Errorf("campaigns: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	campaigns := &campaignHandler{campaigns: m}
	huma.Register(api, listCampaignsOperation, campaigns.listCampaigns)
	huma.Register(api, createCampaignOperation, campaigns.createCampaign)
	huma.Register(api, getCampaignOperation, campaigns.getCampaign)
	huma.Register(api, replaceCampaignOperation, campaigns.replaceCampaign)
	huma.Register(api, deleteCampaignOperation, campaigns.deleteCampaign)
	huma.Register(api, scheduleCampaignOperation, campaigns.scheduleCampaign)
	huma.Register(api, unscheduleCampaignOperation, campaigns.unscheduleCampaign)
	huma.Register(api, testCampaignOperation, campaigns.testCampaign)

	deliveries := &deliveryHandler{campaigns: m}
	huma.Register(api, markCampaignOpenedOperation, deliveries.markCampaignOpened)
	huma.Register(api, unsubscribeOperation, deliveries.unsubscribe)
	huma.Register(api, receiveResendWebhookOperation, deliveries.receiveResendWebhook)
}
