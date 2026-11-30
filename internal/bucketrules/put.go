package bucketrules

// Writing the bucket's map (#1097): the README.txt and contents.json files
// beside Stackstead's backups that say what each folder holds. Only the
// names proto.ValidMapKey allows are written, so a map can never replace an
// object restic or WAL-G keeps.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// PutFiles writes files into repo's bucket, each under the storage's own
// prefix (the part of the address before stackstead/). It stops at the first
// file the bucket refuses.
func PutFiles(ctx context.Context, repo proto.Repo, files []proto.BucketFile) error {
	if len(files) == 0 {
		return nil
	}
	host, secure, bucket, root, tail, ok := splitRepo(repo.URL)
	if !ok {
		return errors.New("the storage address could not be read")
	}
	for _, f := range files {
		if !proto.ValidMapKey(f.Key, tail) {
			return fmt.Errorf("%s is not a place a map file may go", f.Key)
		}
		if len(f.Body) > proto.MapFileLimit {
			return fmt.Errorf("%s is too large", f.Key)
		}
	}
	c, err := minio.New(host, &minio.Options{
		Creds: credentials.NewStaticV4(repo.AccessKeyID, repo.SecretKey, ""), Secure: secure, Region: regionFor(host, repo.Region),
	})
	if err != nil {
		return errors.New("the storage address could not be read")
	}
	// A plain, MD5-checked upload: every S3-compatible store takes it, where
	// some refuse minio's chunked signing over plain http.
	for _, f := range files {
		ct := "text/plain; charset=utf-8"
		if strings.HasSuffix(f.Key, ".json") {
			ct = "application/json"
		}
		if _, err := c.PutObject(ctx, bucket, path.Join(root, f.Key), bytes.NewReader(f.Body), int64(len(f.Body)),
			minio.PutObjectOptions{ContentType: ct, SendContentMd5: true, DisableContentSha256: true}); err != nil {
			return fmt.Errorf("could not write %s: %s", f.Key, detailOf(err))
		}
	}
	return nil
}

// splitRepo is parseRepo's pieces for writing: the storage's own folder in
// the bucket ("" or "backups") and the repository's last folder (a
// workspace id, or "platform").
func splitRepo(raw string) (host string, secure bool, bucket, root, tail string, ok bool) {
	host, secure, bucket, prefixes, ok := parseRepo(raw)
	if !ok {
		return "", false, "", "", "", false
	}
	// prefixes[0] is "<root>/stackstead/<tail>/" or "/stackstead/<tail>/".
	p := strings.Trim(prefixes[0], "/")
	p = strings.TrimSuffix(p, "/")
	segs := strings.Split(p, "/")
	tail = segs[len(segs)-1]
	root = strings.Join(segs[:len(segs)-2], "/")
	return host, secure, bucket, root, tail, true
}
