// Package bucketrules reads a backup bucket's lifecycle rules and says
// whether one would expire or delete the objects Stackstead keeps under
// stackstead/. Such a rule silently breaks backups: restic and WAL-G never
// rewrite what they stored, so once the bucket removes a file the restore
// points that need it cannot be restored (#777, #601).
//
// Providers differ: AWS S3, Cloudflare R2, Backblaze B2 and MinIO all answer
// GetBucketLifecycleConfiguration; others may not. A provider that cannot
// answer is reported as unchecked, never as "no rules".
package bucketrules

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/minio/minio-go/v7/pkg/lifecycle"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Check reads the bucket of repo (s3:<endpoint>/<bucket>/<prefix>/stackstead/<workspace>)
// and judges its lifecycle rules against the folder Stackstead writes in.
func Check(ctx context.Context, repo proto.Repo) *proto.ExpiryCheck {
	host, secure, bucket, prefix, ok := parseRepo(repo.URL)
	if !ok {
		return unchecked("the storage address could not be read")
	}
	region := repo.Region
	if region == "" {
		region = "us-east-1"
	}
	c, err := minio.New(host, &minio.Options{
		Creds: credentials.NewStaticV4(repo.AccessKeyID, repo.SecretKey, ""), Secure: secure, Region: region,
	})
	if err != nil {
		return unchecked("the storage address could not be read")
	}
	cfg, err := c.GetBucketLifecycle(ctx, bucket)
	if err != nil {
		var er minio.ErrorResponse
		if errors.As(err, &er) {
			switch er.Code {
			case "NoSuchLifecycleConfiguration":
				return &proto.ExpiryCheck{State: proto.ExpiryNone}
			case "NotImplemented", "MethodNotAllowed", "XNotImplemented", "UnsupportedOperation":
				return unchecked("this storage does not offer a way to read its expiry rules")
			case "AccessDenied":
				return unchecked("the key is not allowed to read the bucket's expiry rules")
			}
		}
		return unchecked("the storage did not answer the question about expiry rules")
	}
	return Judge(cfg, prefix)
}

func unchecked(why string) *proto.ExpiryCheck {
	return &proto.ExpiryCheck{State: proto.ExpiryUnchecked, Reason: why}
}

// parseRepo splits a restic S3 URL into what a client needs and the object
// prefix Stackstead's files start with ("stackstead/", or "<prefix>/stackstead/"
// when the storage has a folder prefix).
func parseRepo(raw string) (host string, secure bool, bucket, prefix string, ok bool) {
	raw = strings.TrimPrefix(raw, "s3:")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", false, "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	// bucket, then optional prefix folders, then "stackstead", then the
	// workspace (or "platform").
	at := len(parts) - 2
	if at < 1 || parts[0] == "" || parts[at] != "stackstead" {
		return "", false, "", "", false
	}
	return u.Host, u.Scheme != "http", parts[0], strings.Join(parts[1:at+1], "/") + "/", true
}

// Judge says which enabled rules of cfg would expire or delete objects
// under prefix (for example "stackstead/"). A rule that applies to a folder
// inside prefix counts too, and a rule for the whole bucket. A rule limited
// to tagged objects is left out: Stackstead writes none.
func Judge(cfg *lifecycle.Configuration, prefix string) *proto.ExpiryCheck {
	var hit []string
	for i, r := range cfg.Rules {
		if !strings.EqualFold(r.Status, "Enabled") || !deletes(r) || tagged(r) {
			continue
		}
		rp := rulePrefix(r)
		if strings.HasPrefix(prefix, rp) || strings.HasPrefix(rp, prefix) {
			name := r.ID
			if name == "" {
				name = "rule " + strconv.Itoa(i+1)
			}
			hit = append(hit, name)
		}
	}
	if len(hit) > 0 {
		return &proto.ExpiryCheck{State: proto.ExpiryRules, Rules: hit, Prefix: prefix}
	}
	return &proto.ExpiryCheck{State: proto.ExpiryNone}
}

// deletes reports a rule that removes live objects by age or date, or moves
// them to an archive class restic can't read without a restore request
// (Glacier Flexible Retrieval, Deep Archive): either way restores fail.
// Moving to a class that is read at once (Standard-IA, Glacier Instant
// Retrieval) is harmless.
func deletes(r lifecycle.Rule) bool {
	return !r.Expiration.IsDaysNull() || !r.Expiration.IsDateNull() || r.AllVersionsExpiration.Days > 0 || archives(r.Transition.StorageClass)
}

// archives reports a storage class whose objects can't be read until restored.
func archives(class string) bool {
	switch strings.ToUpper(strings.TrimSpace(class)) {
	case "GLACIER", "DEEP_ARCHIVE":
		return true
	}
	return false
}

func tagged(r lifecycle.Rule) bool {
	return !r.RuleFilter.Tag.IsEmpty() || len(r.RuleFilter.And.Tags) > 0
}

func rulePrefix(r lifecycle.Rule) string {
	switch {
	case r.RuleFilter.And.Prefix != "":
		return r.RuleFilter.And.Prefix
	case r.RuleFilter.Prefix != "":
		return r.RuleFilter.Prefix
	}
	return r.Prefix
}
