package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type s3ObjectStore struct {
	client *minio.Client
	bucket string
}

var observerObjectStore *s3ObjectStore

func newS3ObjectStoreFromEnv() (*s3ObjectStore, error) {
	endpoint := strings.TrimSpace(os.Getenv("OBSERVER_S3_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("OBSERVER_S3_BUCKET"))
	accessKey := strings.TrimSpace(os.Getenv("OBSERVER_S3_ACCESS_KEY_ID"))
	secretKey := strings.TrimSpace(os.Getenv("OBSERVER_S3_SECRET_ACCESS_KEY"))
	region := strings.TrimSpace(os.Getenv("OBSERVER_S3_REGION"))
	configured := endpoint != "" || bucket != "" || accessKey != "" || secretKey != ""
	if !configured {
		return nil, nil
	}
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return nil, errors.New("S3 journal configuration is incomplete")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("OBSERVER_S3_ENDPOINT must be an HTTP(S) endpoint")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("OBSERVER_S3_ENDPOINT must not include a path")
	}
	if region == "" {
		region = "auto"
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds: credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: u.Scheme == "https",
		Region: region,
		BucketLookup: minio.BucketLookupDNS,
	})
	if err != nil {
		return nil, err
	}
	return &s3ObjectStore{client: client, bucket: bucket}, nil
}

func (s *s3ObjectStore) get(key string) ([]byte, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, false, err
	}
	defer obj.Close()
	data, err := io.ReadAll(obj)
	if err != nil {
		resp := minio.ToErrorResponse(err)
		if resp.Code == "NoSuchKey" || resp.Code == "NoSuchBucket" {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

func (s *s3ObjectStore) put(key string, data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: "application/json"})
	return err
}

func (s *s3ObjectStore) checkReadWrite() error {
	key := "system/observer-storage-check.json"
	payload := []byte("{\"ready\":true}")
	if err := s.put(key, payload); err != nil { return err }
	got, found, err := s.get(key)
	if err != nil { return err }
	if !found || !bytes.Equal(got, payload) { return errors.New("S3 journal write/read verification failed") }
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}
