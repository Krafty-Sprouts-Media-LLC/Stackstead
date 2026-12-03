// Tests for reading which restore points a bucket holds (#1307).
package bucketrules

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// SnapshotIDs lists the workspace's snapshots/ folder and nothing else, and
// only reads: a rehearsal must never write to the live bucket.
func TestSnapshotIDsListsOnlyAndReadsOnly(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		prefix := r.URL.Query().Get("prefix")
		w.Header().Set("Content-Type", "application/xml")
		var b strings.Builder
		fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>bkt</Name><Prefix>%s</Prefix><KeyCount>2</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated>`, prefix)
		for _, id := range []string{"aaaa1111", "bbbb2222"} {
			fmt.Fprintf(&b, `<Contents><Key>%s%s</Key><Size>300</Size><ETag>"x"</ETag><LastModified>2026-12-01T10:00:00.000Z</LastModified></Contents>`, prefix, id)
		}
		b.WriteString(`</ListBucketResult>`)
		_, _ = w.Write([]byte(b.String()))
	}))
	defer srv.Close()
	repo := proto.Repo{URL: "s3:" + srv.URL + "/bkt/backups/stackstead/ws1", AccessKeyID: "id", SecretKey: "s", Region: "us-east-1"}
	ids, err := SnapshotIDs(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"aaaa1111", "bbbb2222"}) {
		t.Fatalf("ids = %v", ids)
	}
	for _, s := range seen {
		if !strings.HasPrefix(s, "GET ") {
			t.Fatalf("a request other than a read: %s", s)
		}
	}
	if !slices.ContainsFunc(seen, func(s string) bool { return strings.Contains(s, "prefix=backups%2Fstackstead%2Fws1%2Fsnapshots%2F") }) {
		t.Fatalf("did not list the snapshots folder: %v", seen)
	}
	if _, err := SnapshotIDs(context.Background(), proto.Repo{URL: "s3:nonsense"}); err == nil {
		t.Fatal("an unreadable address was listed")
	}
}
