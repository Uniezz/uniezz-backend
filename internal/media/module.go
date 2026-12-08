// Package media stores user uploads such as avatars, feed images and chat attachments. Clients upload files straight to S3-compatible storage through presigned URLs; other modules keep only a media ID and ask this package for a URL to show.
package media

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/safehttp"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ mediaStore = (*repository)(nil)

type mediaStore interface {
	createPending(ctx context.Context, ownerUserID uuid.UUID, kind Kind, objectKey, contentType string, sizeBytes int64, fileName *string) (*mediaRow, error)
	getOwnedPending(ctx context.Context, id, ownerUserID uuid.UUID, kind Kind) (*mediaRow, error)
	markReady(ctx context.Context, id, ownerUserID uuid.UUID, kind Kind) error
	getReady(ctx context.Context, id uuid.UUID) (*mediaRow, error)
	markDeleting(ctx context.Context, id uuid.UUID) error
	markManyDeleting(ctx context.Context, ids []uuid.UUID) error
	getDeleting(ctx context.Context, id uuid.UUID) (*mediaRow, error)
	deleteDeleting(ctx context.Context, id uuid.UUID) error
	markAbandonedDeleting(ctx context.Context, olderThan time.Duration) error
	listDeleting(ctx context.Context, limit int) ([]uuid.UUID, error)
	markOwnerDeleting(ctx context.Context, ownerUserID uuid.UUID) ([]uuid.UUID, error)
	listUnreviewed(ctx context.Context, f imageFilter) ([]mediaRow, error)
	markReviewed(ctx context.Context, id uuid.UUID, kinds []Kind) error
	markRemoved(ctx context.Context, id uuid.UUID, kinds []Kind) (string, error)
}

var _ objectStore = (*objectStorage)(nil)

type objectStore interface {
	headObject(ctx context.Context, key string) (size int64, contentType string, err error)
	presignPut(ctx context.Context, key, contentType string, size int64) (string, error)
	presignGet(ctx context.Context, key string, fileName *string) (string, error)
	publicURL(key string) (string, error)
	putObject(ctx context.Context, key, contentType string, body []byte) error
	copyObject(ctx context.Context, sourceKey, key string) error
	deleteObject(ctx context.Context, key string) error
}

const (
	importUserAgent = "UniezzMedia/1.0"
	importTimeout   = 10 * time.Second
)

type Module struct {
	storage    objectStore
	repo       mediaStore
	httpClient *http.Client
}

func New(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config, runner *jobs.Runner) (Module, error) {
	storage, err := newObjectStorage(ctx, cfg)
	if err != nil {
		return Module{}, err
	}

	if err := storage.checkBucket(ctx); err != nil {
		slog.WarnContext(ctx, "media storage bucket is unavailable", "error", err)
	}

	m := Module{storage: storage, repo: newRepository(database.New(pool)), httpClient: safehttp.New(safehttp.Config{UserAgent: importUserAgent, Timeout: importTimeout}).HTTP()}
	if err := jobs.Register(runner, m.cleanup, jobs.Options{Timeout: 5 * time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("media: %w", err)
	}
	if err := jobs.Schedule(runner, "media-cleanup", CleanupArgs{}, time.Hour); err != nil {
		return Module{}, fmt.Errorf("media: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	uploads := &uploadHandler{media: m}
	images := &imageHandler{media: m}
	huma.Register(api, createUploadOperation, uploads.createUpload)
	huma.Register(api, listUnreviewedImagesOperation, images.listUnreviewed)
	huma.Register(api, markImageReviewedOperation, images.markReviewed)
	huma.Register(api, removeImageOperation, images.removeImage)
}
