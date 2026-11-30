// Tests for writing the bucket's map (#1097).
package bucketrules

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestSplitRepo(t *testing.T) {
	_, _, bucket, root, tail, ok := splitRepo("s3:https://e.example/bkt/backups/x/stackstead/ws1")
	if !ok || bucket != "bkt" || root != "backups/x" || tail != "ws1" {
		t.Fatalf("got %q %q %q %v", bucket, root, tail, ok)
	}
	_, _, _, root, tail, ok = splitRepo("s3:https://e.example/bkt/stackstead/platform")
	if !ok || root != "" || tail != "platform" {
		t.Fatalf("no prefix: got %q %q %v", root, tail, ok)
	}
}

// The files land under the storage's own prefix, and a key that could
// overwrite restic's data is refused before anything is written.
func TestPutFiles(t *testing.T) {
	var mu sync.Mutex
	got := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusOK)
			return
		}
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got[r.URL.Path] = string(b)
		mu.Unlock()
		w.Header().Set("ETag", `"x"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	ws := "0192a3b4-c5d6-7e8f-9a0b-1c2d3e4f5a6b"
	repo := proto.Repo{URL: "s3:" + srv.URL + "/bkt/backups/stackstead/" + ws, AccessKeyID: "id", SecretKey: "s", Region: "us-east-1"}
	err := PutFiles(context.Background(), repo, []proto.BucketFile{
		{Key: "stackstead/README.txt", Body: []byte("top")},
		{Key: "stackstead/" + ws + "/README.txt", Body: []byte("ws")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["/bkt/backups/stackstead/README.txt"] != "top" || got["/bkt/backups/stackstead/"+ws+"/README.txt"] != "ws" {
		t.Fatalf("wrote %v", got)
	}
	clear(got)
	err = PutFiles(context.Background(), repo, []proto.BucketFile{
		{Key: "stackstead/README.txt", Body: []byte("top")},
		{Key: "stackstead/" + ws + "/config", Body: []byte("bad")},
	})
	if err == nil || !strings.Contains(err.Error(), "config") || len(got) != 0 {
		t.Fatalf("a restic file was not refused first: %v, wrote %v", err, got)
	}
}
