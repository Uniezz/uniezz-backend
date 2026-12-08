package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"strings"

	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type objectStorage struct {
	client         *s3.Client
	presign        *s3.PresignClient
	bucket         string
	publicMediaURL string
}

func newObjectStorage(ctx context.Context, cfg *config.Config) (*objectStorage, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.S3Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.S3AccessKeyID, cfg.S3SecretAccessKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load S3 configuration: %w", err)
	}

	return &objectStorage{
		client:         newS3Client(awsCfg, cfg.S3Endpoint, cfg.S3ForcePathStyle),
		presign:        s3.NewPresignClient(newS3Client(awsCfg, publicEndpoint(cfg), cfg.S3ForcePathStyle)),
		bucket:         cfg.S3Bucket,
		publicMediaURL: cfg.MediaPublicURL,
	}, nil
}

func newS3Client(awsCfg aws.Config, endpoint string, pathStyle bool) *s3.Client {
	return s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = pathStyle
	})
}

func publicEndpoint(cfg *config.Config) string {
	if cfg.S3PublicEndpoint != "" {
		return cfg.S3PublicEndpoint
	}
	return cfg.S3Endpoint
}

func (s *objectStorage) checkBucket(ctx context.Context) error {
	if _, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)}); err != nil {
		return fmt.Errorf("check S3 bucket %q: %w", s.bucket, err)
	}
	return nil
}

func (s *objectStorage) headObject(ctx context.Context, key string) (int64, string, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		var notFound *types.NotFound
		if errors.As(err, &notFound) {
			return 0, "", ErrUploadMismatch
		}
		return 0, "", fmt.Errorf("head media object: %w", err)
	}
	return aws.ToInt64(out.ContentLength), aws.ToString(out.ContentType), nil
}

func (s *objectStorage) putObject(ctx context.Context, key, contentType string, body []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(int64(len(body))),
		Body:          bytes.NewReader(body),
	})
	if err != nil {
		return fmt.Errorf("put media object: %w", err)
	}
	return nil
}

func (s *objectStorage) copyObject(ctx context.Context, sourceKey, key string) error {
	_, err := s.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(s.bucket),
		Key:        aws.String(key),
		CopySource: aws.String(s.bucket + "/" + sourceKey),
	})
	if err != nil {
		return fmt.Errorf("copy media object: %w", err)
	}
	return nil
}

func (s *objectStorage) deleteObject(ctx context.Context, key string) error {
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}); err != nil {
		return fmt.Errorf("delete media object: %w", err)
	}
	return nil
}

func (s *objectStorage) presignPut(ctx context.Context, key, contentType string, size int64) (string, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
		IfNoneMatch:   aws.String("*"),
	}, s3.WithPresignExpires(uploadURLTTL))
	if err != nil {
		return "", fmt.Errorf("presign media upload: %w", err)
	}
	return req.URL, nil
}

func (s *objectStorage) presignGet(ctx context.Context, key string, fileName *string) (string, error) {
	input := &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}
	if fileName != nil {
		input.ResponseContentDisposition = aws.String(mime.FormatMediaType("attachment", map[string]string{"filename": *fileName}))
	}
	req, err := s.presign.PresignGetObject(ctx, input, s3.WithPresignExpires(PrivateURLTTL))
	if err != nil {
		return "", fmt.Errorf("presign media download: %w", err)
	}
	return req.URL, nil
}

func (s *objectStorage) publicURL(key string) (string, error) {
	if s.publicMediaURL == "" {
		return "", errors.New("MEDIA_PUBLIC_URL is not configured")
	}
	return strings.TrimRight(s.publicMediaURL, "/") + "/" + key, nil
}
