package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

var observerStore *s3StateStore

type s3StateStore struct {
	client *s3.Client
	bucket string
}

func newS3StateStore(ctx context.Context) (*s3StateStore, error) {
	endpoint := strings.TrimSpace(os.Getenv("OBSERVER_S3_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("OBSERVER_S3_BUCKET"))
	accessKey := strings.TrimSpace(os.Getenv("OBSERVER_S3_ACCESS_KEY_ID"))
	secretKey := strings.TrimSpace(os.Getenv("OBSERVER_S3_SECRET_ACCESS_KEY"))
	region := strings.TrimSpace(os.Getenv("OBSERVER_S3_REGION"))
	if endpoint == "" && bucket == "" && accessKey == "" && secretKey == "" && region == "" {
		return nil, nil // Local-disk mode remains available for development only.
	}
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return nil, errors.New("S3 persistence requires OBSERVER_S3_ENDPOINT, OBSERVER_S3_BUCKET, OBSERVER_S3_ACCESS_KEY_ID and OBSERVER_S3_SECRET_ACCESS_KEY")
	}
	if region == "" { region = "auto" }
	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
	)
	if err != nil { return nil, err }
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = strings.EqualFold(strings.TrimSpace(os.Getenv("OBSERVER_S3_URL_STYLE")), "path")
	})
	return &s3StateStore{client: client, bucket: bucket}, nil
}

func (s *s3StateStore) get(ctx context.Context, key string) ([]byte, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		var missing *types.NoSuchKey
		if errors.As(err, &missing) { return nil, os.ErrNotExist }
		return nil, err
	}
	defer out.Body.Close()
	return io.ReadAll(io.LimitReader(out.Body, 64<<20))
}

func (s *s3StateStore) put(ctx context.Context, key string, body []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key),
		Body: bytes.NewReader(body), ContentLength: aws.Int64(int64(len(body))),
		ContentType: aws.String("application/json"),
	})
	return err
}
