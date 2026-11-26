// Tests for the hold pipe (issue #539): the shell's user swaps the pipe, or
// the folder it goes in, for a link to a host file at each step, and the
// host file is never handed over or written, and the answer is never "yes".
package holdpipe_test

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/holdpipe"
)

const name = ".stackstead-term-test"

// world is a copy's root with a /tmp, and a host file outside it.
func world(t *testing.T) (root, host string) {
	t.Helper()
	root = t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "tmp"), 0o1777); err != nil {
		t.Fatal(err)
	}
	host = filepath.Join(t.TempDir(), "host-file")
	if err := os.WriteFile(host, []byte("host contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, host
}

// reader opens the pipe as the hook does (read and write, so it never
// blocks) and returns what was written into it.
func reader(t *testing.T, path string) func() string {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return func() string {
		b := make([]byte, 16)
		n, _ := f.Read(b)
		return string(b[:n])
	}
}

// swap replaces path with a link to target, as a process in the copy could.
func swap(t *testing.T, path, target string) {
	t.Helper()
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// untouched fails when the host file changed in content or owner.
func untouched(t *testing.T, host string) {
	t.Helper()
	b, err := os.ReadFile(host)
	if err != nil || string(b) != "host contents" {
		t.Fatalf("host file = %q, %v", b, err)
	}
	fi, err := os.Stat(host)
	if err != nil {
		t.Fatal(err)
	}
	if st := fi.Sys().(*syscall.Stat_t); int(st.Uid) != os.Geteuid() {
		t.Fatalf("host file now belongs to %d", st.Uid)
	}
}

// otherUser is a user to hand the pipe to: nobody when the test runs as
// root (as the helper does), else the test's own user.
func otherUser() (int, int) {
	if os.Geteuid() == 0 {
		return 65534, 65534
	}
	return os.Geteuid(), os.Getegid()
}

func TestMakeGiveAnswerClose(t *testing.T) {
	root, _ := world(t)
	p, err := holdpipe.Make(root, "tmp", name)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "tmp", name)
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeNamedPipe == 0 || fi.Mode().Perm() != 0o600 {
		t.Fatalf("pipe = %v, %v", fi, err)
	}
	uid, gid := otherUser()
	if err := p.Give(uid, gid); err != nil {
		t.Fatal(err)
	}
	fi, _ = os.Lstat(path)
	if st := fi.Sys().(*syscall.Stat_t); int(st.Uid) != uid || int(st.Gid) != gid {
		t.Fatalf("pipe owner = %d:%d", st.Uid, st.Gid)
	}
	read := reader(t, path)
	if err := p.Answer(true); err != nil {
		t.Fatal(err)
	}
	if a := read(); a != "y\n" {
		t.Fatalf("answer = %q", a)
	}
	if err := p.Answer(false); err != nil {
		t.Fatal(err)
	}
	if a := read(); a != "n\n" {
		t.Fatalf("answer = %q", a)
	}
	p.Close()
	p.Close()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("the pipe is still there: %v", err)
	}
	if err := p.Answer(true); err == nil {
		t.Fatal("a closed pipe was answered")
	}
}

// No reader: the answer does not wait.
func TestAnswerWithoutReader(t *testing.T) {
	root, _ := world(t)
	p, err := holdpipe.Make(root, "tmp", name)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Answer(true); err == nil {
		t.Fatal("answered with nobody reading")
	}
}

// Swapped between being made and being handed over: Give fails, the host
// file keeps its owner, and an answer is "no".
func TestSwapBeforeGive(t *testing.T) {
	root, host := world(t)
	p, err := holdpipe.Make(root, "tmp", name)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	path := filepath.Join(root, "tmp", name)
	read := reader(t, path)
	swap(t, path, host)
	uid, gid := otherUser()
	if err := p.Give(uid, gid); !errors.Is(err, holdpipe.ErrMoved) {
		t.Fatalf("give = %v", err)
	}
	if err := p.Check(); !errors.Is(err, holdpipe.ErrMoved) {
		t.Fatalf("check = %v", err)
	}
	if err := p.Answer(true); !errors.Is(err, holdpipe.ErrMoved) {
		t.Fatalf("answer = %v", err)
	}
	if a := read(); a != "n\n" {
		t.Fatalf("the hook read %q", a)
	}
	untouched(t, host)
	p.Close()
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("close removed what it did not make: %v", err)
	}
	untouched(t, host)
}

// Swapped after being handed over and before the answer: the answer is
// "no", into the pipe only, and the host file is untouched.
func TestSwapBeforeAnswer(t *testing.T) {
	root, host := world(t)
	p, err := holdpipe.Make(root, "tmp", name)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	uid, gid := otherUser()
	if err := p.Give(uid, gid); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "tmp", name)
	read := reader(t, path)
	swap(t, path, host)
	if err := p.Answer(true); !errors.Is(err, holdpipe.ErrMoved) {
		t.Fatalf("answer = %v", err)
	}
	if a := read(); a != "n\n" {
		t.Fatalf("the hook read %q", a)
	}
	untouched(t, host)
}

// A copy's /tmp that is a link (to a host folder, absolute or relative) is
// refused, and nothing is made where it points.
func TestFolderLinkRefused(t *testing.T) {
	for _, target := range []string{"abs", "rel"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			hostDir := t.TempDir()
			to := hostDir
			if target == "rel" {
				to, _ = filepath.Rel(root, hostDir)
			}
			if err := os.Symlink(to, filepath.Join(root, "tmp")); err != nil {
				t.Fatal(err)
			}
			if p, err := holdpipe.Make(root, "tmp", name); err == nil {
				p.Close()
				t.Fatal("made a pipe through a link")
			}
			if _, err := os.Lstat(filepath.Join(hostDir, name)); !os.IsNotExist(err) {
				t.Fatalf("something was made in the host folder: %v", err)
			}
		})
	}
}

// A name already taken by a link to a host file is refused.
func TestNameTakenRefused(t *testing.T) {
	root, host := world(t)
	if err := os.Symlink(host, filepath.Join(root, "tmp", name)); err != nil {
		t.Fatal(err)
	}
	if p, err := holdpipe.Make(root, "tmp", name); err == nil {
		p.Close()
		t.Fatal("made a pipe over a link")
	}
	untouched(t, host)
}

func TestBadNames(t *testing.T) {
	root, _ := world(t)
	for _, n := range []string{"", ".", "..", "a/b", "../x"} {
		if p, err := holdpipe.Make(root, "tmp", n); err == nil {
			p.Close()
			t.Fatalf("made %q", n)
		}
	}
}

// A nil pipe is no pipe.
func TestNilPipe(t *testing.T) {
	var p *holdpipe.Pipe
	if p.Answer(true) == nil || p.Give(0, 0) == nil || p.Check() == nil {
		t.Fatal("a nil pipe answered")
	}
	p.Close()
}

// A copy's root is reached through /proc/<pid>/root, a link the kernel
// resolves itself: opening it as the root works, and the folder inside is
// still resolved without links.
func TestRootThroughProc(t *testing.T) {
	dir := t.TempDir()
	p, err := holdpipe.Make("/proc/self/root", dir, name)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if fi, err := os.Lstat(filepath.Join(dir, name)); err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("pipe = %v, %v", fi, err)
	}
}
