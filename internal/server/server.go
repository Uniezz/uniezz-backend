// Package server lists the modules that make up the public HTTP API. cmd/api
// and cmd/openapi both register through it, so the committed spec always
// describes what the server serves.
package server

import (
	"context"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/apify"
	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/campaigns"
	"github.com/Uniezz/uniezz-backend/internal/chat"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/connections"
	"github.com/Uniezz/uniezz-backend/internal/faq"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/housing"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/meetups"
	"github.com/Uniezz/uniezz-backend/internal/moderation"
	"github.com/Uniezz/uniezz-backend/internal/posthog"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/stats"
	"github.com/Uniezz/uniezz-backend/internal/stores"
	"github.com/Uniezz/uniezz-backend/internal/study"
	"github.com/Uniezz/uniezz-backend/internal/telegram"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Modules struct {
	Auth        auth.Module
	Media       media.Module
	Chat        chat.Module
	Push        push.Module
	Profile     profile.Module
	Feed        feed.Module
	FAQ         faq.Module
	Connections connections.Module
	Study       study.Module
	Housing     housing.Module
	Meetups     meetups.Module
	Moderation  moderation.Module
	Rewards     rewards.Module
	Campaigns   campaigns.Module
	Stats       stats.Module
	Jobs        *jobs.Runner
}

func New(ctx context.Context, db *pgxpool.Pool, cfg *config.Config) (Modules, error) {
	runner := jobs.NewRunner(db, cfg.JobWorkers, cfg.JobPollInterval)
	mediaModule, err := media.New(ctx, db, cfg, runner)
	if err != nil {
		return Modules{}, fmt.Errorf("initialize media: %w", err)
	}

	pushModule, err := push.New(db, mediaModule, cfg.ExpoAccessToken, runner)
	if err != nil {
		return Modules{}, err
	}

	rewardsModule, err := rewards.New(db, pushModule, runner)
	if err != nil {
		return Modules{}, err
	}
	translator := translate.New(translate.APIURL, cfg.GoogleTranslateAPIKey)
	feedModule, err := feed.New(db, mediaModule, rewardsModule, pushModule, translator, runner)
	if err != nil {
		return Modules{}, err
	}
	studyModule, err := study.New(db, mediaModule, rewardsModule, pushModule, translator, runner)
	if err != nil {
		return Modules{}, err
	}

	moderators := telegram.New(telegram.APIURL, cfg.TelegramBotToken, cfg.TelegramChatID).Thread(cfg.TelegramModerationThreadID)
	housingModule, err := housing.New(db, mediaModule, apify.New(apify.APIURL, cfg.ApifyToken), moderators, translator, rewardsModule, pushModule, runner)
	if err != nil {
		return Modules{}, err
	}

	chatModule, err := chat.New(db, mediaModule, feedModule, studyModule, rewardsModule, pushModule, runner)
	if err != nil {
		return Modules{}, err
	}

	newcomers := telegram.New(telegram.APIURL, cfg.TelegramBotToken, cfg.TelegramChatID).Thread(cfg.TelegramNewcomersThreadID)
	profileModule, err := profile.New(db, mediaModule, []profile.UserForgetter{feedModule, studyModule, chatModule, housingModule}, rewardsModule, newcomers, chatModule, pushModule, translator, runner)
	if err != nil {
		return Modules{}, err
	}
	connectionsModule, err := connections.New(db, profileModule, rewardsModule, pushModule, chatModule, runner)
	if err != nil {
		return Modules{}, err
	}

	profileModule.SetConnectionsService(connectionsModule)

	faqModule := faq.New(db, cfg.FAQPublisherEmails, rewardsModule)

	mailModule := mail.NewResendSender(cfg)
	authModule, err := auth.New(db, cfg, mailModule, profileModule, profileModule, profileModule, studyModule, runner)
	if err != nil {
		return Modules{}, err
	}

	campaignsModule, err := campaigns.New(db, cfg, pushModule, mail.NewResendCampaignSender(cfg), mediaModule, runner)
	if err != nil {
		return Modules{}, err
	}

	meetupsModule, err := meetups.New(db, profileModule, chatModule, pushModule, moderators, runner)
	if err != nil {
		return Modules{}, err
	}

	moderationModule, err := moderation.New(db, feedModule, profileModule, connectionsModule, studyModule, chatModule, housingModule, meetupsModule, authModule, mailModule, pushModule, mediaModule, moderators, runner)
	if err != nil {
		return Modules{}, err
	}

	statsModule := stats.New(profileModule, posthog.New(posthog.APIURL, cfg.PostHogPersonalAPIKey, cfg.PostHogProjectID), stores.New(stores.AppStoreURL, stores.GooglePlayURL), cfg.Env)

	return Modules{Auth: authModule, Media: mediaModule, Chat: chatModule, Push: pushModule, Profile: profileModule, Feed: feedModule, FAQ: faqModule, Connections: connectionsModule, Study: studyModule, Housing: housingModule, Meetups: meetupsModule, Moderation: moderationModule, Rewards: rewardsModule, Campaigns: campaignsModule, Stats: statsModule, Jobs: runner}, nil
}

func (m Modules) Register(api huma.API) {
	api.UseMiddleware(m.Auth.Guard(api))
	m.Auth.Register(api)
	m.Media.Register(api)
	m.Profile.Register(api)
	m.Feed.Register(api)
	m.FAQ.Register(api)
	m.Connections.Register(api)
	m.Chat.Register(api)
	m.Push.Register(api)
	m.Study.Register(api)
	m.Housing.Register(api)
	m.Meetups.Register(api)
	m.Moderation.Register(api)
	m.Rewards.Register(api)
	m.Campaigns.Register(api)
	m.Stats.Register(api)
}
