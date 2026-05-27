// Package objstore wraps the MinIO/S3 client used to store package artifacts
// (skill tarballs, MCP archives). The portal-api never streams files itself —
// it issues presigned PUTs to publishers and presigned GETs to install
// tokens. The bucket is created on first use.
package objstore

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Client struct {
	mc      *minio.Client // internal — used for BucketExists / MakeBucket / etc.
	presign *minio.Client // public — used to mint URLs the host CLI can reach.
	bucket  string
}

type Config struct {
	// Endpoint is the host:port (no scheme) portal-api itself reaches MinIO
	// at. Inside docker that's typically `minio:9000`.
	Endpoint string
	// PublicEndpoint is the host:port the *consumer* of presigned URLs
	// reaches MinIO at. From a developer's host machine that's
	// `localhost:9000`. Falls back to Endpoint when empty.
	PublicEndpoint string
	AccessKey      string
	SecretKey      string
	UseSSL         bool
	Bucket         string
	Region         string
}

func New(ctx context.Context, cfg Config) (*Client, error) {
	mc, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("minio new: %w", err)
	}
	publicEP := cfg.PublicEndpoint
	if publicEP == "" {
		publicEP = cfg.Endpoint
	}
	presign, err := minio.New(publicEP, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("minio presign client: %w", err)
	}
	c := &Client{mc: mc, presign: presign, bucket: cfg.Bucket}
	exists, err := mc.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("bucket exists: %w", err)
	}
	if !exists {
		if err := mc.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{Region: cfg.Region}); err != nil {
			return nil, fmt.Errorf("create bucket: %w", err)
		}
	}
	return c, nil
}

// PresignPut returns an upload URL plus the canonical s3:// URI for the
// object. The publisher PUTs to the URL with their artifact bytes; the
// canonical URI is what we record on the version row.
func (c *Client) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, string, error) {
	u, err := c.presign.PresignedPutObject(ctx, c.bucket, key, ttl)
	if err != nil {
		return "", "", err
	}
	return u.String(), fmt.Sprintf("s3://%s/%s", c.bucket, key), nil
}

// PresignGet returns a download URL for a previously stored object.
func (c *Client) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := c.presign.PresignedGetObject(ctx, c.bucket, key, ttl, url.Values{})
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// Bucket exposes the configured bucket name.
func (c *Client) Bucket() string { return c.bucket }
