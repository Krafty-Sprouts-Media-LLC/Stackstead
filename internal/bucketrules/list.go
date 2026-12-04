package bucketrules

// Reading which restore points a bucket holds, for a rehearsal of a rebuild
// (#1307): the control server never holds a workspace's backup key, so it
// cannot open the repository, but it can see that each restore point's
// snapshot file is there. Only a list is made; nothing is written.

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// SnapshotIDs lists the snapshot ids in repo (the names of the files in its
// snapshots/ folder).
func SnapshotIDs(ctx context.Context, repo proto.Repo) ([]string, error) {
	host, secure, bucket, prefixes, ok := parseRepo(repo.URL)
	if !ok {
		return nil, errors.New("the storage address could not be read")
	}
	c, err := minio.New(host, &minio.Options{
		Creds: credentials.NewStaticV4(repo.AccessKeyID, repo.SecretKey, ""), Secure: secure, Region: regionFor(host, repo.Region),
	})
	if err != nil {
		return nil, errors.New("the storage address could not be read")
	}
	folder := prefixes[0] + "snapshots/"
	var ids []string
	for o := range c.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: folder}) {
		if o.Err != nil {
			return nil, fmt.Errorf("could not list %s: %s", folder, detailOf(o.Err))
		}
		ids = append(ids, path.Base(o.Key))
	}
	return ids, nil
}
