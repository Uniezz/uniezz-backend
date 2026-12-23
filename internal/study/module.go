// Package study owns what students share about their courses: the course
// catalogue with ratings, files and comments, the professors imported from
// POL-on that students rate, and the programmes imported from POL-on.
package study

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/translate"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	createLimit  = 30
	createWindow = time.Hour
)

var _ mediaService = media.Module{}

type mediaService interface {
	CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkDeleting(ctx context.Context, mediaID uuid.UUID) error
	MarkDeletingMany(ctx context.Context, mediaIDs []uuid.UUID) error
	Delete(ctx context.Context, mediaID uuid.UUID) error
	URLOf(ctx context.Context, ref media.Ref) (string, error)
}

var _ rewardService = rewards.Module{}

type rewardService interface {
	Grant(ctx context.Context, userID uuid.UUID, reason rewards.Reason, refID, actorID *uuid.UUID) (int, error)
}

var _ notifier = push.Module{}

type notifier interface {
	Notify(ctx context.Context, args push.SendArgs) error
}

var _ translator = translate.Client{}

type translator interface {
	Enabled() bool
	Translate(ctx context.Context, texts []string, source string, target translate.Language) ([]string, string, error)
}

var _ limiter = (*ratelimit.Limiter)(nil)

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx           database.Transactor
	courses      *courseRepository
	files        *fileRepository
	comments     *commentRepository
	professors   *professorRepository
	reviews      *professorReviewRepository
	programmes   *programmeRepository
	translations *translationRepository
	media        mediaService
	rewards      rewardService
	push         notifier
	translator   translator
	limiter      limiter
	radon        *radonClient
	jobs         *jobs.Runner
}

func New(pool *pgxpool.Pool, mediaModule mediaService, rewardsModule rewardService, pushModule notifier, translator translator, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:           db,
		courses:      newCourseRepository(db),
		files:        newFileRepository(db),
		comments:     newCommentRepository(db),
		professors:   newProfessorRepository(db),
		reviews:      newProfessorReviewRepository(db),
		programmes:   newProgrammeRepository(db),
		translations: newTranslationRepository(db),
		media:        mediaModule,
		rewards:      rewardsModule,
		push:         pushModule,
		translator:   translator,
		limiter:      ratelimit.New(pool, "study-create", createLimit, createWindow),
		radon:        newRadonClient(radonURL),
		jobs:         runner,
	}

	if err := jobs.Register(runner, m.importProfessors, jobs.Options{Timeout: importTimeout, MaxAttempts: importAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.importAllProfessors, jobs.Options{Timeout: importAllTimeout, MaxAttempts: importAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Schedule(runner, importAllSchedule, ImportAllProfessorsArgs{}, importInterval); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.importProgrammes, jobs.Options{Timeout: importTimeout, MaxAttempts: importAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.importAllProgrammes, jobs.Options{Timeout: importAllTimeout, MaxAttempts: importAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Schedule(runner, importProgrammesSchedule, ImportAllProgrammesArgs{}, importProgrammesInterval); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.translateCourse, jobs.Options{Timeout: translateTimeout, MaxAttempts: translateMaxAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.translateCourseFile, jobs.Options{Timeout: translateTimeout, MaxAttempts: translateMaxAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.translateCourseComment, jobs.Options{Timeout: translateTimeout, MaxAttempts: translateMaxAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.translateProfessorReview, jobs.Options{Timeout: translateTimeout, MaxAttempts: translateMaxAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.translatePending, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Schedule(runner, translatePendingSchedule, TranslatePendingArgs{}, translatePendingEvery); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Register(runner, m.announceNewReviews, jobs.Options{Timeout: newReviewsTimeout, MaxAttempts: newReviewsAttempts}); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	if err := jobs.Schedule(runner, "study-new-reviews", NewReviewsArgs{}, newReviewsEvery); err != nil {
		return Module{}, fmt.Errorf("study: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	courses := &courseHandler{study: m}
	files := &fileHandler{study: m}
	comments := &commentHandler{study: m}
	professors := &professorHandler{study: m}
	reviews := &professorReviewHandler{study: m}
	programmes := &programmeHandler{study: m}

	huma.Register(api, createCourseOperation, courses.createCourse)
	huma.Register(api, listCoursesOperation, courses.listCourses)
	huma.Register(api, listSimilarCoursesOperation, courses.listSimilarCourses)
	huma.Register(api, getCourseOperation, courses.getCourse)
	huma.Register(api, updateCourseOperation, courses.updateCourse)
	huma.Register(api, deleteCourseOperation, courses.deleteCourse)
	huma.Register(api, rateCourseOperation, courses.rateCourse)
	huma.Register(api, deleteMyCourseRatingOperation, courses.deleteMyCourseRating)
	huma.Register(api, addCourseFileOperation, files.addCourseFile)
	huma.Register(api, listCourseFilesOperation, files.listCourseFiles)
	huma.Register(api, searchFilesOperation, files.searchFiles)
	huma.Register(api, getFileOperation, files.getFile)
	huma.Register(api, deleteFileOperation, files.deleteFile)
	huma.Register(api, addCourseCommentOperation, comments.addCourseComment)
	huma.Register(api, listCourseCommentsOperation, comments.listCourseComments)
	huma.Register(api, deleteCommentOperation, comments.deleteComment)
	huma.Register(api, listProfessorsOperation, professors.listProfessors)
	huma.Register(api, getProfessorOperation, professors.getProfessor)
	huma.Register(api, rateProfessorOperation, professors.rateProfessor)
	huma.Register(api, deleteMyProfessorRatingOperation, professors.deleteMyProfessorRating)
	huma.Register(api, reviewProfessorOperation, reviews.reviewProfessor)
	huma.Register(api, listProfessorReviewsOperation, reviews.listProfessorReviews)
	huma.Register(api, deleteMyProfessorReviewOperation, reviews.deleteMyProfessorReview)
	huma.Register(api, listProgrammesOperation, programmes.listProgrammes)
}
