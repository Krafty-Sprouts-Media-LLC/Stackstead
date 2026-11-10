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
	_, err := r.Prepare(ctx, "/bin/railpack", app, "apps/web", nil, filepath.Dir(app), filepath.Dir(app))
	if err == nil || err.Error() != "Railpack found no supported language in apps/web. Add a Dockerfile, or point the build folder at the app." {
		t.Fatalf("nothing detected: %v", err)
	}

	// Any other failure gives Railpack's own last lines.
	r.Run = func(context.Context, string, []string) (string, error) {
		return "reading package.json: unexpected end of JSON input\n", errors.New("exit status 1")
	}
	if _, err := r.Prepare(ctx, "/bin/railpack", app, "apps/web", nil, filepath.Dir(app), filepath.Dir(app)); err == nil || !strings.Contains(err.Error(), "unexpected end of JSON input") {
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

// The plan is written to a fresh folder the helper makes outside the
// checkout, never to a path the repository could name or link (#171).
func TestRailpack_PlanNeverInsideTheCheckout(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	checkout := filepath.Join(base, "src")
	app := filepath.Join(checkout, "apps", "web")
	_ = os.MkdirAll(app, 0o755)
	r := &agent.Railpack{Dir: t.TempDir(), Run: func(context.Context, string, []string) (string, error) { return "", nil }}
	plan, err := r.Prepare(ctx, "/bin/railpack", app, "apps/web", nil, base, checkout)
	if err != nil {
		t.Fatal(err)
	}
	rel, _ := filepath.Rel(checkout, plan)
	if !strings.HasPrefix(rel, "..") || !strings.HasPrefix(plan, base) {
		t.Fatalf("plan at %s: inside the checkout %s or outside the build folder %s", plan, checkout, base)
	}
	if st, err := os.Lstat(filepath.Dir(plan)); err != nil || !st.IsDir() {
		t.Fatalf("plan folder %v", err)
	}
}

// A program already in the tools folder is used only when it is the one
// fetched and checked; anything else is fetched again (#172).
func TestRailpack_PlantedProgramIsReplaced(t *testing.T) {
	ctx := context.Background()
	good := tarball(t, "#!/bin/sh\necho railpack\n")
	fetches := 0
	dir := t.TempDir()
	r := &agent.Railpack{Dir: dir, Fetch: func(context.Context, string) (io.ReadCloser, error) {
		fetches++
		return io.NopCloser(bytes.NewReader(good)), nil
	}, Sums: map[string]string{"amd64": agent.SHA256Hex(good)}}
	bin := filepath.Join(dir, "railpack-v"+agent.RailpackVersion+"-amd64", "railpack")
	_ = os.MkdirAll(filepath.Dir(bin), 0o700)
	_ = os.WriteFile(bin, []byte("#!/bin/sh\necho planted\n"), 0o755)
	got, err := r.Ensure(ctx, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(got); string(b) != "#!/bin/sh\necho railpack\n" || fetches != 1 {
		t.Fatalf("used %q after %d fetches", b, fetches)
	}
}

// A checkout with a link leading outside it is refused before Railpack
// reads anything (#173).
func TestRailpack_LinkOutsideTheCheckoutRefused(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	checkout := filepath.Join(base, "src")
	app := filepath.Join(checkout, "apps", "web")
	_ = os.MkdirAll(app, 0o755)
	secret := filepath.Join(t.TempDir(), "secret.txt")
	_ = os.WriteFile(secret, []byte("server's own file"), 0o600)
	if err := os.Symlink(secret, filepath.Join(app, "package.json")); err != nil {
		t.Skip("this system does not let tests make links:", err)
	}
	ran := false
	r := &agent.Railpack{Dir: t.TempDir(), Run: func(context.Context, string, []string) (string, error) { ran = true; return "", nil }}
	_, err := r.Prepare(ctx, "/bin/railpack", app, "apps/web", nil, base, checkout)
	if err == nil || !strings.Contains(err.Error(), "links to a place outside the repository") || ran {
		t.Fatalf("a link outside: %v (ran %v)", err, ran)
	}
}
