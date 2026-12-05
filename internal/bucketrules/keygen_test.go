// Tests for finding the highest backup key generation in a bucket (#251).
package bucketrules

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// bucketOf serves a bucket holding keys, listed one folder at a time.
func bucketOf(t *testing.T, keys []string) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.RawQuery)
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		prefix := r.URL.Query().Get("prefix")
		var b strings.Builder
		fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>bkt</Name><Prefix>%s</Prefix><Delimiter>/</Delimiter><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated>`, prefix)
		done := map[string]bool{}
		for _, k := range keys {
			rest, ok := strings.CutPrefix(k, prefix)
			if !ok {
				continue
			}
			if i := strings.Index(rest, "/"); i >= 0 {
				p := prefix + rest[:i+1]
				if !done[p] {
					done[p] = true
					fmt.Fprintf(&b, `<CommonPrefixes><Prefix>%s</Prefix></CommonPrefixes>`, p)
				}
				continue
			}
			fmt.Fprintf(&b, `<Contents><Key>%s</Key><Size>1</Size><ETag>"x"</ETag><LastModified>2026-12-01T10:00:00.000Z</LastModified></Contents>`, k)
		}
		b.WriteString(`</ListBucketResult>`)
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(b.String()))
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

// A control server rebuilt from nothing finds the highest g<n> in storage,
// so it never gives a new key a number already used; generation 1 (no
// /g<n>) counts as 1.
func TestHighestKeyGeneration(t *testing.T) {
	srv, seen := bucketOf(t, []string{
		"backups/stackstead/ws1/config",
		"backups/stackstead/wal/svc1/gen1/wal_005/000000010000000000000001.br",
		"backups/stackstead/wal/svc1/gen2/g3/wal_005/000000010000000000000009.br",
		"backups/stackstead/wal/svc2/gen3/g2/basebackups_005/base_1/x",
		"backups/stackstead/wal/svc2/gen4/gx/y",
	})
	repo := proto.Repo{URL: "s3:" + srv.URL + "/bkt/backups/stackstead/ws1", AccessKeyID: "id", SecretKey: "s", Region: "us-east-1"}
	n, err := HighestKeyGeneration(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("highest = %d, want 3", n)
	}
	for _, s := range *seen {
		if !strings.HasPrefix(s, "GET ") {
			t.Fatalf("a request other than a read: %s", s)
		}
	}

	none, _ := bucketOf(t, []string{"stackstead/wal/svc1/gen1/wal_005/a.br"})
	n, err = HighestKeyGeneration(context.Background(), proto.Repo{URL: "s3:" + none.URL + "/bkt/stackstead/ws1", AccessKeyID: "id", SecretKey: "s"})
	if err != nil || n != 1 {
		t.Fatalf("no g<n>: %d, %v", n, err)
	}
	if _, err := HighestKeyGeneration(context.Background(), proto.Repo{URL: "s3:nonsense"}); err == nil {
		t.Fatal("an unreadable address was listed")
	}
}

func TestHighestKeyGenerationStorageDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := HighestKeyGeneration(ctx, proto.Repo{URL: "s3:" + srv.URL + "/bkt/stackstead/ws1", AccessKeyID: "id", SecretKey: "s"}); err == nil {
		t.Fatal("a storage that did not answer gave a number")
	}
}
