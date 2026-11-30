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
	"path"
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
	host, secure, bucket, prefixes, ok := parseRepo(repo.URL)
	if !ok {
		return unchecked("the storage address could not be read")
	}
	region := regionFor(host, repo.Region)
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
				return uncheckedWith(host, "this storage does not offer a way to read its expiry rules", detailOf(err))
			case "AccessDenied":
				return uncheckedWith(host, "the key is not allowed to read the bucket's expiry rules", detailOf(err))
			}
		}
		// Any other answer stays "unchecked", never "fine": providers differ in
		// the code they return, so the code and message are kept for the log.
		return uncheckedWith(host, "the storage answered the question about expiry rules with an error: "+detailOf(err), detailOf(err))
	}
	res := Judge(cfg, prefixes...)
	// Said as the folder Stackstead keeps everything in, not one workspace's.
	if res.Prefix != "" {
		res.Prefix = path.Dir(strings.TrimSuffix(res.Prefix, "/")) + "/"
	}
	return res
}

// r2Hint tells where to look when the check cannot read a Cloudflare R2
// bucket's rules: R2 has no other way to see them than its own dashboard.
const r2Hint = "Check in Cloudflare: R2, the bucket, Settings, Object lifecycle rules. Nothing there may delete or move objects under stackstead/. The default rule that aborts unfinished uploads is fine."

// isR2 reports a Cloudflare R2 endpoint.
func isR2(host string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSuffix(host, ".")), ".r2.cloudflarestorage.com") ||
		strings.Contains(strings.ToLower(host), ".r2.cloudflarestorage.com:")
}

// regionFor is the region to sign with: the one set on the storage, else
// "auto" for R2 (which has no regions) and us-east-1 for the rest.
func regionFor(host, region string) string {
	switch {
	case region != "":
		return region
	case isR2(host):
		return "auto"
	}
	return "us-east-1"
}

// detailOf is the provider's own error code and message, for people to read
// and for the control server's log. Cut short so a page of HTML stays small.
func detailOf(err error) string {
	var er minio.ErrorResponse
	d := err.Error()
	if errors.As(err, &er) {
		d = er.Code
		if er.Message != "" {
			d += ": " + er.Message
		}
		if er.StatusCode != 0 {
			d += " (HTTP " + strconv.Itoa(er.StatusCode) + ")"
		}
	}
	if r := []rune(d); len(r) > 200 {
		d = string(r[:200]) + "…"
	}
	return d
}

// uncheckedWith is unchecked plus, for R2, where to look in Cloudflare.
func uncheckedWith(host, why, detail string) *proto.ExpiryCheck {
	e := unchecked(why)
	e.Detail = detail
	if isR2(host) {
		e.Hint = r2Hint
	}
	return e
}

func unchecked(why string) *proto.ExpiryCheck {
	return &proto.ExpiryCheck{State: proto.ExpiryUnchecked, Reason: why}
}

// parseRepo splits a restic S3 URL into what a client needs and the object
// prefixes Stackstead's files start with: this workspace's own folder
// ("stackstead/<workspace>/", with the storage's folder prefix in front when
// it has one) and the database folder ("stackstead/wal/") that every
// workspace's databases share. A rule on another workspace's folder is none
// of this workspace's business (#1014).
func parseRepo(raw string) (host string, secure bool, bucket string, prefixes []string, ok bool) {
	raw = strings.TrimPrefix(raw, "s3:")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", false, "", nil, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	// bucket, then optional prefix folders, then "stackstead", then the
	// workspace (or "platform").
	at := len(parts) - 2
	if at < 1 || parts[0] == "" || parts[at] != "stackstead" {
		return "", false, "", nil, false
	}
	root := strings.Join(parts[1:at+1], "/") + "/"
	return u.Host, u.Scheme != "http", parts[0], []string{root + parts[at+1] + "/", root + "wal/"}, true
}

// Judge says which enabled rules of cfg would expire or delete objects
// under any of prefixes (for example "stackstead/ws1/"). A rule that applies
// to a folder inside a prefix counts too, and a rule for the whole bucket. A
// rule limited to tagged objects is left out: Stackstead writes none. A rule
// that filters on object size is kept in: restic's packs and its small index
// and snapshot files span every size, so it cannot be told apart from one that
// matters, and a false alarm is cheaper than a lost restore point.
func Judge(cfg *lifecycle.Configuration, prefixes ...string) *proto.ExpiryCheck {
	var hit []string
	for i, r := range cfg.Rules {
		if !strings.EqualFold(r.Status, "Enabled") || !deletes(r) || tagged(r) {
			continue
		}
		rp := rulePrefix(r)
		if touches(rp, prefixes) {
			name := r.ID
			if name == "" {
				name = "rule " + strconv.Itoa(i+1)
			}
			hit = append(hit, name)
		}
	}
	if len(hit) > 0 {
		return &proto.ExpiryCheck{State: proto.ExpiryRules, Rules: hit, Prefix: prefixes[0]}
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

// touches reports a rule prefix that covers, or lies inside, one of prefixes.
func touches(rp string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(p, rp) || strings.HasPrefix(rp, p) {
			return true
		}
	}
	return false
}
