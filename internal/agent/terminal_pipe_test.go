// Tests for the hold pipe against a shell that swaps it (issue #539): the
// helper runs as root and the pipe sits in a folder the shell's user can
// change, so swapping the pipe for a link to a file outside must never make
// the helper hand over or write to that file, and the held command must not
// run.
package agent_test

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// The pipe is swapped for a link to a host file after the hook asked and
// before the person answers: the answer goes nowhere but the pipe, it is
// "no", the host file is untouched, and the command is neither run nor
// recorded.
func TestHoldPipeSwappedBeforeAnswer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("terminals run on Linux")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	vol := filepath.Join(dir, "vol")
	if err := os.MkdirAll(vol, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(vol, "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	host := filepath.Join(t.TempDir(), "host-file")
	if err := os.WriteFile(host, []byte("host contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	s := &termSink{frames: map[uint32][]byte{}}
	tm := &agent.Terminals{Host: agent.HostShell, HostUser: me.Username, HostTmp: tmp, Send: s.send, Frame: s.frame}
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID, Kind: proto.TermServer, Cols: 80, Rows: 24,
		Hold: true, Protect: []proto.TermPath{{Name: "data", Path: vol}}})
	defer tm.CloseAll()
	if o := s.of(proto.TypeTermOpened); len(o) != 1 || !strings.Contains(o[0], `"hold":true`) {
		t.Fatalf("opened = %v, closed = %v", o, s.of(proto.TypeTermClose))
	}
	defer func() {
		if t.Failed() {
			t.Logf("out=%q", s.output(termID))
		}
	}()
	time.Sleep(300 * time.Millisecond) // the first prompt

	tm.Input(termID, []byte("rm -rf "+vol+"\r"))
	termWait(t, "the ask", func() bool { return len(s.of(proto.TypeTermAsk)) == 1 })
	pipes, _ := filepath.Glob(filepath.Join(tmp, ".stackstead-term-*"))
	if len(pipes) != 1 {
		t.Fatalf("pipes = %v", pipes)
	}
	if err := os.Rename(pipes[0], pipes[0]+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(host, pipes[0]); err != nil {
		t.Fatal(err)
	}
	tm.Answer(proto.TermAnswer{StreamID: termID, Run: true})
	if b, err := os.ReadFile(host); err != nil || string(b) != "host contents" {
		t.Fatalf("host file = %q, %v", b, err)
	}

	// The hook got "no" through the pipe it holds, so the shell goes on.
	tm.Input(termID, []byte("echo next-line\r"))
	termWait(t, "the next line", func() bool { return strings.Count(s.output(termID), "next-line\r\n") >= 2 })
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("the held command ran through a swapped pipe")
	}
	for _, c := range s.of(proto.TypeTermCommand) {
		if strings.Contains(c, "rm -rf") {
			t.Fatalf("the held command was recorded as run: %s", c)
		}
	}
}

// A copy's bash terminal gets its hold pipe in the copy's /tmp, named to
// the hook by its path inside the copy.
func TestHoldPipeInCopy(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("terminals run on Linux")
	}
	tm, d, s := termWorld("/bin/bash")
	d.root = t.TempDir()
	if err := os.Mkdir(filepath.Join(d.root, "tmp"), 0o1777); err != nil {
		t.Fatal(err)
	}
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID, Kind: proto.TermPart, ServiceID: "web", Copy: 1, Cols: 80, Rows: 24, Hold: true})
	defer tm.CloseAll()
	if o := s.of(proto.TypeTermOpened); len(o) != 1 || !strings.Contains(o[0], `"hold":true`) {
		t.Fatalf("opened = %v", o)
	}
	spec, _ := d.last()
	var hold string
	for _, e := range spec.Env {
		if v, ok := strings.CutPrefix(e, "__SS_HOLD="); ok {
			hold = v
		}
	}
	if !strings.HasPrefix(hold, "/tmp/.stackstead-term-") {
		t.Fatalf("hold = %q", hold)
	}
	if fi, err := os.Lstat(filepath.Join(d.root, hold)); err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("pipe = %v, %v", fi, err)
	}
}

// The pipe is swapped for a link to a host file between being made and
// being handed over: the terminal opens without the hook holding (the
// control server holds dangerous lines itself), the host file is untouched,
// and the link is left alone when the terminal ends.
func TestHoldPipeSwappedBeforeGive(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("terminals run on Linux")
	}
	host := filepath.Join(t.TempDir(), "host-file")
	if err := os.WriteFile(host, []byte("host contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	tm, d, s := termWorld("/bin/bash")
	d.root, d.swap = t.TempDir(), host
	if err := os.Mkdir(filepath.Join(d.root, "tmp"), 0o1777); err != nil {
		t.Fatal(err)
	}
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID, Kind: proto.TermPart, ServiceID: "web", Copy: 1, Cols: 80, Rows: 24, Hold: true})
	if o := s.of(proto.TypeTermOpened); len(o) != 1 || strings.Contains(o[0], `"hold":true`) {
		t.Fatalf("opened = %v, closed = %v", o, s.of(proto.TypeTermClose))
	}
	tm.CloseAll()
	if b, err := os.ReadFile(host); err != nil || string(b) != "host contents" {
		t.Fatalf("host file = %q, %v", b, err)
	}
	links, _ := filepath.Glob(filepath.Join(d.root, "tmp", ".stackstead-term-????????????????"))
	if len(links) != 1 {
		t.Fatalf("left in /tmp = %v", links)
	}
	if fi, err := os.Lstat(links[0]); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was removed or changed: %v, %v", fi, err)
	}
}
