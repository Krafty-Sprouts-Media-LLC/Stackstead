// Tests for building without a Dockerfile: Railpack is fetched at its
// pinned version and checked against its published checksum, and when it
// finds nothing it knows how to build, the message says what to do.
package agent_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

// tarball is a release archive holding one file named railpack.
func tarball(t *testing.T, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "railpack", Mode: 0o755, Size: int64(len(body))})
	_, _ = tw.Write([]byte(body))
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

func TestRailpack_NothingDetectedSaysWhat(t *testing.T) {
	ctx := context.Background()
	app := filepath.Join(t.TempDir(), "apps", "web")
	_ = os.MkdirAll(app, 0o755)
	r := &agent.Railpack{
		Dir: t.TempDir(),
		Run: func(context.Context, string, []string) (string, error) {
			return "ERROR No provider was detected for this app\n", errors.New("exit status 1")
		},
	}
	_, err := r.Prepare(ctx, "/bin/railpack", app, "apps/web", nil)
	if err == nil || err.Error() != "Railpack found no supported language in apps/web. Add a Dockerfile, or point the build folder at the app." {
		t.Fatalf("nothing detected: %v", err)
	}

	// Any other failure gives Railpack's own last lines.
	r.Run = func(context.Context, string, []string) (string, error) {
		return "reading package.json: unexpected end of JSON input\n", errors.New("exit status 1")
	}
	if _, err := r.Prepare(ctx, "/bin/railpack", app, "apps/web", nil); err == nil || !strings.Contains(err.Error(), "unexpected end of JSON input") {
		t.Fatalf("another failure: %v", err)
	}
}

func TestRailpack_FetchedOnceAndCheckedAgainstItsChecksum(t *testing.T) {
	ctx := context.Background()
	good := tarball(t, "#!/bin/sh\necho railpack\n")
	fetches := 0
	r := &agent.Railpack{Dir: t.TempDir(), Fetch: func(_ context.Context, url string) (io.ReadCloser, error) {
		fetches++
		if !strings.Contains(url, "/v"+agent.RailpackVersion+"/") {
			t.Fatalf("fetched %s, not the pinned version", url)
		}
		return io.NopCloser(bytes.NewReader(good)), nil
	}, Sums: map[string]string{"amd64": agent.SHA256Hex(good)}}
	bin, err := r.Ensure(ctx, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "#!/bin/sh\necho railpack\n" {
		t.Fatalf("binary %q", b)
	}
	if _, err := r.Ensure(ctx, "amd64"); err != nil || fetches != 1 {
		t.Fatalf("second ensure: %v after %d fetches", err, fetches)
	}

	// A download that does not match the published checksum is refused and not kept.
	r2 := &agent.Railpack{Dir: t.TempDir(), Fetch: func(context.Context, string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(tarball(t, "tampered"))), nil
	}, Sums: map[string]string{"amd64": agent.SHA256Hex(good)}}
	if _, err := r2.Ensure(ctx, "amd64"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("a tampered download: %v", err)
	}
	if entries, _ := os.ReadDir(r2.Dir); len(entries) != 0 {
		t.Fatalf("kept %v after a bad download", entries)
	}
}
