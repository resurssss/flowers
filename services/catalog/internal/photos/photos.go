// Package photos stores product photos in MinIO (scenario 9).
//
// The browser never talks to MinIO directly by its Docker name: it uses the
// gateway path /media/{bucket}/{key}, which Nginx proxies to minio:9000 with the
// Host header minio:9000. So a URL presigned for http://minio:9000/... stays
// valid when its scheme and host are replaced with /media.
package photos

import (
	"context"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"bloomy.local/services/catalog/internal/app"
)

// MinIO implements app.Photos.
type MinIO struct {
	c      *minio.Client
	bucket string
}

// New makes a client for endpoint host:port (no TLS inside Docker).
func New(endpoint, accessKey, secretKey, bucket string) (*MinIO, error) {
	c, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: false,
		Region: "us-east-1", // no extra request to ask MinIO for its region
	})
	if err != nil {
		return nil, err
	}
	return &MinIO{c: c, bucket: bucket}, nil
}

var _ app.Photos = (*MinIO)(nil)

func (m *MinIO) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := m.c.PresignedPutObject(ctx, m.bucket, key, ttl)
	if err != nil {
		return "", err
	}
	return publicPath(u), nil
}

// publicPath turns http://minio:9000/bucket/key?query into /media/bucket/key?query.
func publicPath(u *url.URL) string {
	p := "/media" + u.EscapedPath()
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return p
}

func (m *MinIO) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	obj, err := m.c.GetObject(ctx, m.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, 0, err
	}
	st, err := obj.Stat()
	if err != nil {
		obj.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, 0, app.ErrNotFound
		}
		return nil, 0, err
	}
	return obj, st.Size, nil
}

func (m *MinIO) Delete(ctx context.Context, key string) error {
	return m.c.RemoveObject(ctx, m.bucket, key, minio.RemoveObjectOptions{})
}

func (m *MinIO) URL(key string) string {
	return "/media/" + m.bucket + "/" + strings.TrimPrefix(key, "/")
}
