// Package moderation takes reports about posts, comments, students, chat messages and groups, and reviews
// student ID photos sent to verify a student. Each report keeps a copy of the reported content, so review
// in a later sprint does not depend on the content still existing.
package moderation

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/chat"
	"github.com/Uniezz/uniezz-backend/internal/connections"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/faq"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/housing"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/study"
	"github.com/Uniezz/uniezz-backend/internal/telegram"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	reportLimit           = 5
	reportWindow          = time.Hour
	anonymiseReportsEvery = 24 * time.Hour
	pruneActionsEvery     = 24 * time.Hour
	verificationLimit     = 3
	verificationWindow    = 24 * time.Hour
)

var (
	_ removableContent = feed.Module{}
	_ removableContent = study.Module{}
	_ removableContent = chat.Module{}
	_ removableContent = housing.Module{}
	_ profileTargets   = profile.Module{}
	_ candidateTargets = connections.Module{}
	_ staffService     = auth.Module{}
	_ mailer           = (*mail.Sender)(nil)
	_ notifier         = push.Module{}
	_ mediaService     = media.Module{}
	_ announcer        = telegram.Thread{}
	_ faqService       = faq.Module{}
)

type reportedContent interface {
	ReportTarget(ctx context.Context, reporterID uuid.UUID, targetType string, id uuid.UUID) (uuid.UUID, map[string]any, error)
}

type removableContent interface {
	reportedContent
	RemoveContent(ctx context.Context, targetType string, id uuid.UUID) (uuid.UUID, error)
}

type profileTargets interface {
	reportedContent
	ResetUsername(ctx context.Context, userID uuid.UUID) error
}

type candidateTargets interface {
	reportedContent
	HideCandidate(ctx context.Context, viewerID, userID uuid.UUID) error
}

type target struct {
	owner    reportedContent
	action   ActionType
	notFound error
}

type staffService interface {
	GrantRole(ctx context.Context, userID uuid.UUID, role auth.Role) error
	RevokeRole(ctx context.Context, userID uuid.UUID, role auth.Role) error
	Ban(ctx context.Context, userID uuid.UUID) (bool, error)
	Unban(ctx context.Context, userID uuid.UUID) (bool, error)
	BannedAt(ctx context.Context, userID uuid.UUID) (*time.Time, error)
	IsVerified(ctx context.Context, userID uuid.UUID) (bool, error)
	Verify(ctx context.Context, userID uuid.UUID) error
	RevokeVerification(ctx context.Context, userID uuid.UUID) error
}

type mediaService interface {
	Claim(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	URLOrNil(ctx context.Context, ref *media.Ref) *string
	MarkDeleting(ctx context.Context, mediaID uuid.UUID) error
	Delete(ctx context.Context, mediaID uuid.UUID) error
}

type faqService interface {
	RejectProposal(ctx context.Context, id uuid.UUID) error
	RemoveEntry(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
}

type announcer interface {
	Send(ctx context.Context, text string) error
}

type mailer interface {
	SendText(ctx context.Context, to, subject, text string) error
}

type notifier interface {
	Notify(ctx context.Context, args push.SendArgs) error
}

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx         database.Transactor
	reports    *reportRepository
	queue      *queueRepository
	targets    map[string]target
	profiles   profileTargets
	candidates candidateTargets
	staff      staffService
	moderators *moderatorRepository
	actions    *actionRepository
	statements *statementRepository
	limiter    limiter
	mail       mailer
	push       notifier
	runner     *jobs.Runner

	verifications *verificationRepository
	verifyLimiter limiter
	media         mediaService
	alerts        announcer
	faq           faqService
}

func New(pool *pgxpool.Pool, feedModule removableContent, profileModule profileTargets, candidates candidateTargets, studyModule removableContent, chatModule removableContent, housingModule removableContent, faqModule faqService, staff staffService, mailSender mailer, pushModule notifier, mediaModule mediaService, alerts announcer, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:      db,
		reports: newReportRepository(db),
		queue:   newQueueRepository(db),
		targets: map[string]target{
			targetPost:            {owner: feedModule, action: ActionRemovePost, notFound: feed.ErrNotFound},
			targetComment:         {owner: feedModule, action: ActionRemoveComment, notFound: feed.ErrNotFound},
			targetFile:            {owner: studyModule, action: ActionRemoveFile, notFound: study.ErrNotFound},
			targetCourse:          {owner: studyModule, action: ActionRemoveCourse, notFound: study.ErrNotFound},
			targetCourseComment:   {owner: studyModule, action: ActionRemoveCourseComment, notFound: study.ErrNotFound},
			targetProfessorReview: {owner: studyModule, action: ActionRemoveProfessorReview, notFound: study.ErrNotFound},
			targetMessage:         {owner: chatModule, action: ActionRemoveMessage, notFound: chat.ErrNotFound},
			targetDormReview:      {owner: housingModule, action: ActionRemoveDormReview, notFound: housing.ErrNotFound},
			targetGroup:           {owner: chatModule, notFound: chat.ErrNotFound},
			targetUser:            {owner: profileModule, notFound: profile.ErrNotFound},
			targetCandidate:       {owner: candidates, notFound: connections.ErrNotFound},
		},
		profiles:   profileModule,
		candidates: candidates,
		staff:      staff,
		moderators: newModeratorRepository(db),
		actions:    newActionRepository(db),
		statements: newStatementRepository(db),
		limiter:    ratelimit.New(pool, "report", reportLimit, reportWindow),
		mail:       mailSender,
		push:       pushModule,
		runner:     runner,
		faq:        faqModule,

		verifications: newVerificationRepository(db),
		verifyLimiter: ratelimit.New(pool, "verification", verificationLimit, verificationWindow),
		media:         mediaModule,
		alerts:        alerts,
	}

	if err := jobs.Register(runner, m.anonymiseReports, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Schedule(runner, "moderation-anonymise-reports", AnonymiseReportsArgs{}, anonymiseReportsEvery); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Register(runner, m.sendStatement, jobs.Options{Timeout: 30 * time.Second, MaxAttempts: 5}); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Register(runner, m.pruneActions, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Schedule(runner, "moderation-prune-actions", PruneActionsArgs{}, pruneActionsEvery); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Register(runner, m.announceReport, jobs.Options{Timeout: 30 * time.Second, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Register(runner, m.announceVerification, jobs.Options{Timeout: 30 * time.Second, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Register(runner, m.expireVerifications, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	if err := jobs.Schedule(runner, "moderation-expire-verifications", ExpireVerificationsArgs{}, expireVerificationsEvery); err != nil {
		return Module{}, fmt.Errorf("moderation: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	reports := &reportHandler{moderation: m}
	huma.Register(api, createReportOperation, reports.createReport)

	queue := &queueHandler{moderation: m}
	huma.Register(api, listQueueOperation, queue.listQueue)
	huma.Register(api, getReportOperation, queue.getReport)
	huma.Register(api, updateReportOperation, queue.updateReport)

	removals := &removalHandler{moderation: m}
	huma.Register(api, removePostOperation, removals.removePost)
	huma.Register(api, removeCommentOperation, removals.removeComment)
	huma.Register(api, removeFileOperation, removals.removeFile)
	huma.Register(api, removeCourseOperation, removals.removeCourse)
	huma.Register(api, removeCourseCommentOperation, removals.removeCourseComment)
	huma.Register(api, removeProfessorReviewOperation, removals.removeProfessorReview)
	huma.Register(api, removeDormReviewOperation, removals.removeDormReview)
	huma.Register(api, removeChatMessageOperation, removals.removeChatMessage)

	moderators := &moderatorHandler{moderation: m}
	huma.Register(api, listModeratorsOperation, moderators.listModerators)
	huma.Register(api, grantModeratorOperation, moderators.grantModerator)
	huma.Register(api, revokeModeratorOperation, moderators.revokeModerator)

	bans := &banHandler{moderation: m}
	huma.Register(api, getBanOperation, bans.getBan)
	huma.Register(api, banUserOperation, bans.banUser)
	huma.Register(api, unbanUserOperation, bans.unbanUser)

	usernames := &usernameHandler{moderation: m}
	huma.Register(api, resetUsernameOperation, usernames.resetUsername)

	actions := &actionHandler{moderation: m}
	huma.Register(api, listActionsOperation, actions.listActions)

	verifications := &verificationHandler{moderation: m}
	huma.Register(api, requestMyVerificationOperation, verifications.requestMyVerification)
	huma.Register(api, getMyVerificationOperation, verifications.getMyVerification)
	huma.Register(api, listVerificationsOperation, verifications.listVerifications)
	huma.Register(api, decideVerificationOperation, verifications.decideVerification)
	huma.Register(api, revokeVerificationOperation, verifications.revokeVerification)

	faqs := &faqHandler{moderation: m}
	huma.Register(api, rejectFaqProposalOperation, faqs.rejectFaqProposal)
	huma.Register(api, removeFaqEntryOperation, faqs.removeFaqEntry)
}
