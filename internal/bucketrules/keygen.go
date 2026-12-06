package bucketrules

// Reading which backup key generations a bucket's point-in-time archives
// were written with (#251): a generation's WAL-G prefix ends in /g<n> from
// generation 2 on (proto.WALPrefixKey). Before making a new key, the control
// server takes one more than the highest it finds in every storage, so a
// control server rebuilt from nothing never gives a new key a number whose
// prefixes already hold changes written with another. Only lists are made;
// nothing is read or written.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// HighestKeyGeneration is the highest key generation of any point-in-time
// prefix in repo's bucket (1 when there is none with /g<n>).
func HighestKeyGeneration(ctx context.Context, repo proto.Repo) (int, error) {
	host, secure, bucket, root, _, ok := splitRepo(repo.URL)
	if !ok {
		return 0, errors.New("the storage address could not be read")
	}
	c, err := minio.New(host, &minio.Options{
		Creds: credentials.NewStaticV4(repo.AccessKeyID, repo.SecretKey, ""), Secure: secure, Region: regionFor(host, repo.Region),
	})
	if err != nil {
		return 0, errors.New("the storage address could not be read")
	}
	folders := func(prefix string) ([]string, error) {
		var out []string
		for o := range c.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: prefix}) {
			if o.Err != nil {
				return nil, fmt.Errorf("could not list %s: %s", prefix, detailOf(o.Err))
			}
			if strings.HasSuffix(o.Key, "/") {
				out = append(out, o.Key)
			}
		}
		return out, nil
	}
	walRoot := path.Join(root, "stackstead/wal") + "/"
	if root == "" {
		walRoot = "stackstead/wal/"
	}
	highest := 1
	services, err := folders(walRoot)
	if err != nil {
		return 0, err
	}
	for _, svc := range services {
		gens, err := folders(svc)
		if err != nil {
			return 0, err
		}
		for _, g := range gens {
			inside, err := folders(g)
			if err != nil {
				return 0, err
			}
			for _, k := range inside {
				name := path.Base(strings.TrimSuffix(k, "/"))
				if n, ok := keyGenFolder(name); ok && n > highest {
					highest = n
				}
			}
		}
	}
	return highest, nil
}

// keyGenFolder reads a folder named g<n>, n 2 or more.
func keyGenFolder(name string) (int, bool) {
	rest, ok := strings.CutPrefix(name, "g")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 2 || strconv.Itoa(n) != rest {
		return 0, false
	}
	return n, true
}
