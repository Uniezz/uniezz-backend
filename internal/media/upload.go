package media

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
)

const uploadURLTTL = 10 * time.Minute

type Upload struct {
	MediaID   uuid.UUID         `json:"mediaId" format:"uuid" doc:"ID to pass to the endpoint that uses the file, e.g. avatarMediaId or bannerMediaId"`
	UploadURL string            `json:"uploadUrl" doc:"Presigned URL to PUT the file to, with the headers below"`
	ExpiresAt time.Time         `json:"expiresAt" doc:"When the upload URL stops working"`
	Headers   map[string]string `json:"headers" doc:"Headers the PUT must send exactly as given; If-None-Match makes the URL write the file only once"`
}

func (m Module) CreateUpload(ctx context.Context, ownerUserID uuid.UUID, kind Kind, contentType string, size int64, fileName *string) (Upload, error) {
	if err := validateUpload(kind, contentType, size); err != nil {
		return Upload{}, err
	}
	fileName, err := cleanFileName(fileName)
	if err != nil {
		return Upload{}, err
	}
	if fileName == nil && kind == KindChat && !slices.Contains(imageTypes, contentType) {
		return Upload{}, fmt.Errorf("%w: a chat file needs a file name", ErrInvalidUpload)
	}

	key := objectKey(kind, contentType)
	expiresAt := time.Now().Add(uploadURLTTL)

	uploadURL, err := m.storage.presignPut(ctx, key, contentType, size)
	if err != nil {
		return Upload{}, err
	}

	item, err := m.repo.createPending(ctx, ownerUserID, kind, key, contentType, size, fileName)
	if err != nil {
		return Upload{}, err
	}

	return Upload{MediaID: item.ID, UploadURL: uploadURL, ExpiresAt: expiresAt, Headers: uploadHeaders(contentType, size)}, nil
}

func uploadHeaders(contentType string, size int64) map[string]string {
	return map[string]string{
		"Content-Type":   contentType,
		"Content-Length": strconv.FormatInt(size, 10),
		"If-None-Match":  "*",
	}
}

func validateUpload(kind Kind, contentType string, size int64) error {
	rule, ok := kindRules[kind]
	if !ok {
		return fmt.Errorf("%w: unsupported kind %q", ErrInvalidUpload, kind)
	}
	maxSize, ok := rule.maxSizes[contentType]
	if !ok {
		return fmt.Errorf("%w: unsupported content type %q for %s", ErrInvalidUpload, contentType, kind)
	}
	if size <= 0 || size > maxSize {
		return fmt.Errorf("%w: size must be between 1 and %d bytes", ErrInvalidUpload, maxSize)
	}
	return nil
}

func objectKey(kind Kind, contentType string) string {
	return kindRules[kind].prefix + "/" + uuid.NewString() + extensions[contentType]
}
