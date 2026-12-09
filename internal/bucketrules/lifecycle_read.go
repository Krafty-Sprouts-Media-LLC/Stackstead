package bucketrules

// Reading a bucket's lifecycle rules with the plain S3 question (#1677).
// minio-go's GetBucketLifecycle adds withUpdatedAt=true, a MinIO-only
// parameter that Cloudflare R2 refuses with HTTP 400, so R2's rules could
// never be read. The standard GET /<bucket>?lifecycle, signed with SigV4,
// is what every S3 storage answers.

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/lifecycle"
	"github.com/minio/minio-go/v7/pkg/signer"
)

// emptySHA256 is the SHA-256 of an empty body, as SigV4 signs a GET.
const emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// readLifecycle asks the storage at host for bucket's lifecycle rules. A
// refusal comes back as a minio.ErrorResponse, so Check reads its code as
// it did before.
func readLifecycle(ctx context.Context, host string, secure bool, bucket, region, keyID, secret string) (*lifecycle.Configuration, error) {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	u := url.URL{Scheme: scheme, Host: host, Path: "/" + bucket, RawQuery: "lifecycle="}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Amz-Content-Sha256", emptySHA256)
	req.Header.Set("X-Amz-Date", time.Now().UTC().Format("20060102T150405Z"))
	signed := signer.SignV4(*req, keyID, secret, "", region)
	hc := &http.Client{Timeout: 30 * time.Second}
	resp, err := hc.Do(signed)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		er := minio.ErrorResponse{StatusCode: resp.StatusCode, BucketName: bucket}
		if xml.Unmarshal(body, &er) != nil || er.Code == "" {
			er.Code = http.StatusText(resp.StatusCode)
		}
		return nil, er
	}
	cfg := lifecycle.NewConfiguration()
	if err := xml.Unmarshal(body, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}
