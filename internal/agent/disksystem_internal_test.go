package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The server's own files are counted once, by what they take, without the
// folders counted elsewhere (#2524).
func TestSystemSize(t *testing.T) {
	root := t.TempDir()
	write := func(name string, n int) string {
		p := filepath.Join(root, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, n), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	big := write("usr/lib/a", 1<<20)
	write("var/lib/docker/overlay/x", 8<<20)
	if err := os.Link(big, filepath.Join(root, "usr/lib/b")); err != nil {
		t.Fatal(err)
	}
	holes := write("swap", 0)
	if err := os.Truncate(holes, 64<<20); err != nil {
		t.Fatal(err)
	}
	got, whole := systemSize(context.Background(), root, []string{filepath.Join(root, "var/lib/docker") + "/"})
	if !whole || got < 1<<20 || got > 2<<20 {
		t.Fatalf("%d bytes (whole %v), want about 1 MB", got, whole)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, whole := systemSize(ctx, root, nil); whole {
		t.Fatal("a measure cut short says it is whole")
	}
}
