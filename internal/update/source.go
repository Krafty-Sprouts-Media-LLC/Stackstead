package update

// Reading the release bucket: any S3-compatible storage (Cloudflare R2 by
// default), with a key that can only read it.

import (
	"context"
	"io"
	"net/url"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Source reads files from the release bucket by path.
type Source interface {
	Get(ctx context.Context, path string) ([]byte, error)
}

// maxObject bounds what one read may return (a release file is well under it).
const maxObject = 512 << 20

type s3Source struct {
	client *minio.Client
	bucket string
	err    error
}

// NewS3Source reads bucket at endpoint (https://... or a bare host) with a
// read-only key.
func NewS3Source(endpoint, bucket, keyID, secret string) Source {
	host, secure := endpoint, true
	if u, err := url.Parse(endpoint); err == nil && u.Host != "" {
		host, secure = u.Host, u.Scheme != "http"
	}
	c, err := minio.New(strings.TrimSuffix(host, "/"), &minio.Options{
		Creds: credentials.NewStaticV4(keyID, secret, ""), Secure: secure, Region: "auto",
	})
	return &s3Source{client: c, bucket: bucket, err: err}
}

func (s *s3Source) Get(ctx context.Context, path string) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	o, err := s.client.GetObject(ctx, s.bucket, path, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = o.Close() }()
	return io.ReadAll(io.LimitReader(o, maxObject))
}
