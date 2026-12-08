// Tests for the helper's terminals (Phase 9, task 1), with a fake exec: who
// a terminal runs as, which shell or client it starts, its size, its echo,
// the bash hook's commands, and that every terminal ends when it is closed
// or when the connection to the control server drops.
package agent_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/holdpipe"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeProc is a terminal whose output the test writes and whose input it reads.
type fakeProc struct {
	out    chan []byte
	mu     sync.Mutex
	in     []byte
	size   [2]int
	echo   bool
	closed bool
	done   chan struct{}
	once   sync.Once
}

func newFakeProc() *fakeProc {
	return &fakeProc{out: make(chan []byte, 16), echo: true, done: make(chan struct{})}
}

func (p *fakeProc) Read(b []byte) (int, error) {
	select {
	case c := <-p.out:
		return copy(b, c), nil
	case <-p.done:
		return 0, io.EOF
	}
}

func (p *fakeProc) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, io.ErrClosedPipe
	}
	p.in = append(p.in, b...)
	return len(b), nil
}

func (p *fakeProc) Resize(cols, rows int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.size = [2]int{cols, rows}
	return nil
}

func (p *fakeProc) Echo() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.echo, nil
}

func (p *fakeProc) setEcho(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.echo = on
}

func (p *fakeProc) Close() error {
	p.once.Do(func() {
		p.mu.Lock()
		p.closed = true
		p.mu.Unlock()
		close(p.done)
	})
	return nil
}

func (p *fakeProc) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// fakeTermDocker is a Docker with copies, image users and files.
type fakeTermDocker struct {
	mu     sync.Mutex
	user   map[string]string      // container -> image USER
	files  map[string][]string    // container -> paths that exist
	specs  []agent.TermSpec       // what was started
	procs  []*fakeProc            // in start order
	copies []proto.ContainerState // the service's copies
	// root is the copy's root for its hold pipe ("" means no pipes); swap,
	// when set, replaces the pipe with a link to it as soon as it is made,
	// as a process in the copy could.
	root string
	swap string
}

func (d *fakeTermDocker) ImageUser(_ context.Context, id string) (string, error) {
	return d.user[id], nil
}

func (d *fakeTermDocker) ImageDir(context.Context, string) (string, error) { return "/app", nil }

func (d *fakeTermDocker) Fifo(_ context.Context, _, name string) (*holdpipe.Pipe, error) {
	if d.root == "" {
		return nil, errors.New("no pipes in the fake")
	}
	p, err := holdpipe.Make(d.root, "tmp", name)
	if err == nil && d.swap != "" {
		path := filepath.Join(d.root, "tmp", name)
		_ = os.Rename(path, path+".moved")
		_ = os.Symlink(d.swap, path)
	}
	return p, err
}

func (d *fakeTermDocker) HasPath(_ context.Context, id, path string) bool {
	return slices.Contains(d.files[id], path)
}

func (d *fakeTermDocker) ExecTTY(_ context.Context, s agent.TermSpec) (agent.TermProc, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := newFakeProc()
	d.specs = append(d.specs, s)
	d.procs = append(d.procs, p)
	return p, nil
}

func (d *fakeTermDocker) list(context.Context, string) ([]proto.ContainerState, error) {
	return d.copies, nil
}

func (d *fakeTermDocker) last() (agent.TermSpec, *fakeProc) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.specs) == 0 {
		return agent.TermSpec{}, nil
	}
	return d.specs[len(d.specs)-1], d.procs[len(d.procs)-1]
}

// termSink is the control server's side: messages and frames.
type termSink struct {
	mu     sync.Mutex
	msgs   []proto.Envelope
	frames map[uint32][]byte
}

func (s *termSink) send(typ string, body any) error {
	b, _ := proto.Encode(typ, body)
	env, _ := proto.Decode(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, env)
	return nil
}

func (s *termSink) frame(id uint32, p []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames[id] = append(s.frames[id], p...)
	return nil
}

// of returns the bodies of messages of one type, in order.
func (s *termSink) of(typ string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, m := range s.msgs {
		if m.Type == typ {
			out = append(out, string(m.Body))
		}
	}
	return out
}

func (s *termSink) output(id uint32) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.frames[id])
}

func termWait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

const termID = proto.TermStreamBase + 7

func termWorld(files ...string) (*agent.Terminals, *fakeTermDocker, *termSink) {
	d := &fakeTermDocker{
		user:   map[string]string{"ss-web-1": "", "ss-web-2": "node"},
		files:  map[string][]string{"ss-web-1": files, "ss-web-2": files},
		copies: []proto.ContainerState{{Name: "ss-web-0", State: "exited"}, {Name: "ss-web-1", State: "running"}, {Name: "ss-web-2", State: "running"}},
	}
	s := &termSink{frames: map[uint32][]byte{}}
	t := &agent.Terminals{Copies: d.list, Docker: d, Send: s.send, Frame: s.frame, EchoEvery: 10 * time.Millisecond}
	return t, d, s
}

func openPart(tm *agent.Terminals, copyN int, client string) {
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID, Kind: proto.TermPart, ServiceID: "web", Copy: copyN, Client: client, Cols: 80, Rows: 24})
}

// An app terminal runs as the user the image names, for every role; an image
// that names none runs as root (owner, 2026-11-26).
func TestTermOpenRunsAsImageUser(t *testing.T) {
	tm, d, s := termWorld("/bin/sh")
	openPart(tm, 2, "")
	spec, _ := d.last()
	if spec.Container != "ss-web-2" || spec.User != "node" {
		t.Fatalf("started %+v, want ss-web-2 as node", spec)
	}
	opened := s.of(proto.TypeTermOpened)
	if len(opened) != 1 || !strings.Contains(opened[0], `"copy":2`) || !strings.Contains(opened[0], `"of":2`) || !strings.Contains(opened[0], `"as":"node"`) {
		t.Fatalf("opened = %v", opened)
	}
	tm.CloseAll()

	tm, d, s = termWorld("/bin/sh")
	openPart(tm, 0, "")
	spec, _ = d.last()
	if spec.Container != "ss-web-1" || spec.User != "" {
		t.Fatalf("started %+v, want the first running copy as the image default", spec)
	}
	if o := s.of(proto.TypeTermOpened); len(o) != 1 || !strings.Contains(o[0], `"as":"root"`) || !strings.Contains(o[0], `"copy":1`) {
		t.Fatalf("opened = %v", o)
	}
	if slices.ContainsFunc(spec.Env, func(e string) bool { return !strings.HasPrefix(e, "TERM=") }) {
		t.Fatalf("a shell without bash got more than TERM: %v", spec.Env)
	}
	tm.CloseAll()
}

func TestTermPicksBashThenSh(t *testing.T) {
	tm, d, s := termWorld("/bin/bash", "/bin/sh")
	openPart(tm, 0, proto.TermShell)
	spec, _ := d.last()
	if spec.Cmd[0] != "/bin/bash" || !strings.Contains(strings.Join(spec.Cmd, " "), "--rcfile") {
		t.Fatalf("bash image ran %q", spec.Cmd)
	}
	if !slices.ContainsFunc(spec.Env, func(e string) bool {
		return strings.HasPrefix(e, "__SS_RC=") && strings.Contains(e, "trap '__ss_debug' DEBUG")
	}) {
		t.Fatal("bash started without the hook")
	}
	if o := s.of(proto.TypeTermOpened); !strings.Contains(o[0], `"bash":true`) {
		t.Fatalf("opened = %v", o)
	}
	tm.CloseAll()

	tm, d, _ = termWorld("/bin/sh")
	openPart(tm, 0, "")
	if spec, _ := d.last(); !slices.Equal(spec.Cmd, []string{"/bin/sh"}) {
		t.Fatalf("sh image ran %q", spec.Cmd)
	}
	tm.CloseAll()
}

func TestTermNoShellSaysSo(t *testing.T) {
	tm, d, s := termWorld()
	openPart(tm, 0, "")
	if spec, _ := d.last(); spec.Cmd != nil {
		t.Fatalf("started %q in an image with no shell", spec.Cmd)
	}
	if c := s.of(proto.TypeTermClose); len(c) != 1 || !strings.Contains(c[0], `"reason":"no-shell"`) {
		t.Fatalf("close = %v", c)
	}
}

// A part with no running copy says so instead of starting anything.
func TestTermNothingRunningSaysSo(t *testing.T) {
	tm, d, s := termWorld("/bin/sh")
	d.copies = []proto.ContainerState{{Name: "ss-web-1", State: "exited"}}
	openPart(tm, 0, "")
	if c := s.of(proto.TypeTermClose); len(c) != 1 || !strings.Contains(c[0], `"reason":"not-running"`) {
		t.Fatalf("close = %v", c)
	}
}

func TestTermDatabaseRunsPsql(t *testing.T) {
	tm, d, s := termWorld("/bin/sh", "/bin/bash")
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID, Kind: proto.TermPart, ServiceID: "db", Client: proto.TermPsql,
		Database: &proto.DBRef{User: "shop", Name: "orders"}, Cols: 80, Rows: 24})
	spec, _ := d.last()
	if !slices.Equal(spec.Cmd, []string{"psql", "-U", "shop", "-d", "orders"}) {
		t.Fatalf("ran %q", spec.Cmd)
	}
	if o := s.of(proto.TypeTermOpened); !strings.Contains(o[0], `"as":"shop"`) || strings.Contains(o[0], `"bash"`) {
		t.Fatalf("opened = %v", o)
	}
	tm.CloseAll()
}

// redis-cli reads the password from the config file inside the copy, so it
// is never on a command line, in the environment the brain sends, or recorded.
func TestTermRedisRunsCli(t *testing.T) {
	tm, d, _ := termWorld("/bin/sh")
	openPart(tm, 0, proto.TermRedis)
	spec, _ := d.last()
	cmd := strings.Join(spec.Cmd, " ")
	if !strings.Contains(cmd, "exec \"$(command -v valkey-cli || echo redis-cli)\"") || !strings.Contains(cmd, "/usr/local/etc/redis/stackstead.conf") {
		t.Fatalf("ran %q", cmd)
	}
	for _, e := range spec.Env {
		if strings.Contains(e, "AUTH") {
			t.Fatalf("password passed in: %q", e)
		}
	}
	tm.CloseAll()
}

func TestTermResize(t *testing.T) {
	tm, d, _ := termWorld("/bin/sh")
	openPart(tm, 0, "")
	spec, p := d.last()
	if spec.Cols != 80 || spec.Rows != 24 {
		t.Fatalf("started at %dx%d", spec.Cols, spec.Rows)
	}
	tm.Resize(proto.TermResize{StreamID: termID, Cols: 132, Rows: 43})
	if p.size != [2]int{132, 43} {
		t.Fatalf("size = %v", p.size)
	}
	tm.CloseAll()
}

// Bytes go both ways, and closing the stream ends the exec without a
// second close message (the control server closed it).
func TestTermCloseEndsExec(t *testing.T) {
	tm, d, s := termWorld("/bin/sh")
	openPart(tm, 0, "")
	_, p := d.last()
	tm.Input(termID, []byte("ls\r"))
	p.out <- []byte("app.js\r\n")
	termWait(t, "output", func() bool { return s.output(termID) == "app.js\r\n" })
	if string(p.in) != "ls\r" {
		t.Fatalf("input = %q", p.in)
	}
	tm.Close(termID)
	if !p.isClosed() || tm.Count() != 0 {
		t.Fatal("the exec was not ended")
	}
	time.Sleep(20 * time.Millisecond)
	if c := s.of(proto.TypeTermClose); len(c) != 0 {
		t.Fatalf("closed by the control server, yet the helper sent %v", c)
	}
}

// The shell exiting on its own (exit, Ctrl+D) is reported once.
func TestTermExitReported(t *testing.T) {
	tm, d, s := termWorld("/bin/sh")
	openPart(tm, 0, "")
	_, p := d.last()
	_ = p.Close()
	termWait(t, "close", func() bool { return len(s.of(proto.TypeTermClose)) == 1 })
	if c := s.of(proto.TypeTermClose); !strings.Contains(c[0], `"reason":"exited"`) {
		t.Fatalf("close = %v", c)
	}
}

// Review Focus 4: when the connection to the control server drops, every
// terminal on the server ends.
func TestTermBrainDropEndsAll(t *testing.T) {
	tm, d, _ := termWorld("/bin/sh")
	openPart(tm, 0, "")
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID + 1, Kind: proto.TermPart, ServiceID: "web", Cols: 80, Rows: 24})
	if tm.Count() != 2 {
		t.Fatalf("open = %d", tm.Count())
	}
	tm.CloseAll()
	for i, p := range d.procs {
		if !p.isClosed() {
			t.Fatalf("terminal %d still runs", i)
		}
	}
	if tm.Count() != 0 {
		t.Fatal("streams not freed")
	}
}

// Review Focus 2: when a prompt turns echo off, the control server hears it
// before the prompt's output, and again when it turns back on.
func TestTermEchoReported(t *testing.T) {
	tm, d, s := termWorld("/bin/sh")
	openPart(tm, 0, "")
	_, p := d.last()
	p.setEcho(false)
	p.out <- []byte("New password: ")
	termWait(t, "output", func() bool { return s.output(termID) != "" })
	s.mu.Lock()
	var order []string
	for _, m := range s.msgs {
		order = append(order, m.Type)
	}
	s.mu.Unlock()
	if e := s.of(proto.TypeTermEcho); len(e) != 1 || !strings.Contains(e[0], `"on":false`) {
		t.Fatalf("echo = %v (messages %v)", e, order)
	}
	p.setEcho(true)
	termWait(t, "echo on", func() bool { return len(s.of(proto.TypeTermEcho)) == 2 })
	if e := s.of(proto.TypeTermEcho); !strings.Contains(e[1], `"on":true`) {
		t.Fatalf("echo = %v", e)
	}
	tm.CloseAll()
}

// The hook's sequence is taken out of the output and sent as a command,
// even when it arrives split across reads; other output passes untouched.
func TestTermHookSequenceTakenOut(t *testing.T) {
	tm, d, s := termWorld("/bin/bash")
	openPart(tm, 0, "")
	spec, p := d.last()
	var nonce string
	for _, e := range spec.Env {
		if i := strings.Index(e, "__ss_n="); i >= 0 {
			nonce = strings.SplitN(e[i+len("__ss_n="):], "\n", 2)[0]
		}
	}
	if nonce == "" {
		t.Fatal("no nonce in the hook")
	}
	seq := "\x1b]6973;" + nonce + ";r;ls -la\a"
	p.out <- []byte("$ ls -la\r\n" + seq[:9])
	p.out <- []byte(seq[9:] + "total 0\r\n\x1b[1mbold\x1b[0m\r\n")
	termWait(t, "command", func() bool { return len(s.of(proto.TypeTermCommand)) == 1 })
	if c := s.of(proto.TypeTermCommand); !strings.Contains(c[0], `"line":"ls -la"`) {
		t.Fatalf("command = %v", c)
	}
	termWait(t, "output", func() bool { return strings.Contains(s.output(termID), "bold") })
	if got := s.output(termID); got != "$ ls -la\r\ntotal 0\r\n\x1b[1mbold\x1b[0m\r\n" {
		t.Fatalf("output = %q", got)
	}
	// A sequence with another nonce is someone else's output, shown as is.
	p.out <- []byte("\x1b]6973;forged;rm -rf /\a")
	termWait(t, "forged output", func() bool { return strings.Contains(s.output(termID), "forged") })
	if len(s.of(proto.TypeTermCommand)) != 1 {
		t.Fatal("a forged sequence was taken as a command")
	}
	tm.CloseAll()
}

// The real hook, in a real bash in a real terminal: `ls -la` run in bash
// comes back as the command, and an empty Enter adds nothing.
func TestTermBashHookSendsCommand(t *testing.T) {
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
	s := &termSink{frames: map[uint32][]byte{}}
	tm := &agent.Terminals{Host: agent.HostShell, HostUser: me.Username, Send: s.send, Frame: s.frame}
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID, Kind: proto.TermServer, Cols: 80, Rows: 24})
	defer tm.CloseAll()
	if o := s.of(proto.TypeTermOpened); len(o) != 1 || !strings.Contains(o[0], `"bash":true`) {
		t.Fatalf("opened = %v, closed = %v", o, s.of(proto.TypeTermClose))
	}
	time.Sleep(300 * time.Millisecond) // the first prompt
	tm.Input(termID, []byte("ls -la /\r"))
	termWait(t, "the command", func() bool { return len(s.of(proto.TypeTermCommand)) >= 1 })
	tm.Input(termID, []byte("\r"))
	tm.Input(termID, []byte("echo one | cat\r"))
	termWait(t, "the second command", func() bool { return len(s.of(proto.TypeTermCommand)) >= 2 })
	time.Sleep(200 * time.Millisecond)
	c := s.of(proto.TypeTermCommand)
	if len(c) != 2 || !strings.Contains(c[0], `"line":"ls -la /"`) || !strings.Contains(c[1], `"line":"echo one | cat"`) {
		t.Fatalf("commands = %v", c)
	}
	if strings.Contains(s.output(termID), "6973;") {
		t.Fatal("the hook's sequence reached the person")
	}
	// A hidden prompt (read -s, as a password prompt does) is noticed in a
	// real terminal, though bash's own line editor also turns echo off.
	if len(s.of(proto.TypeTermEcho)) != 0 {
		t.Fatalf("the line editor read as a password prompt: %v", s.of(proto.TypeTermEcho))
	}
	tm.Input(termID, []byte("read -rs x\r"))
	termWait(t, "echo off", func() bool { return len(s.of(proto.TypeTermEcho)) >= 1 })
	if e := s.of(proto.TypeTermEcho); !strings.Contains(e[0], `"on":false`) {
		t.Fatalf("echo = %v", e)
	}
}

// The hook holds a command the danger list stops: it does not run until the
// person answers; Leave drops it (and only it), Run it anyway runs it once.
// A command the list lets through runs without asking.
func TestBashHookHolds(t *testing.T) {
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
	s := &termSink{frames: map[uint32][]byte{}}
	tm := &agent.Terminals{Host: agent.HostShell, HostUser: me.Username, HostTmp: t.TempDir(), Send: s.send, Frame: s.frame}
	tm.Open(context.Background(), proto.TermOpen{StreamID: termID, Kind: proto.TermServer, Cols: 80, Rows: 24,
		Hold: true, Protect: []proto.TermPath{{Name: "data", Path: vol}}})
	defer tm.CloseAll()
	if o := s.of(proto.TypeTermOpened); len(o) != 1 || !strings.Contains(o[0], `"hold":true`) {
		t.Fatalf("opened = %v, closed = %v", o, s.of(proto.TypeTermClose))
	}
	time.Sleep(300 * time.Millisecond) // the first prompt

	tm.Input(termID, []byte("echo safe-one\r"))
	defer func() {
		if t.Failed() {
			t.Logf("out=%q", s.output(termID))
		}
	}()
	termWait(t, "a safe command", func() bool { return strings.Count(s.output(termID), "safe-one\r\n") >= 2 })
	if a := s.of(proto.TypeTermAsk); len(a) != 0 {
		t.Fatalf("a safe command was asked about: %v", a)
	}

	tm.Input(termID, []byte("rm -rf "+vol+"; echo after-rm\r"))
	termWait(t, "the ask", func() bool { return len(s.of(proto.TypeTermAsk)) == 1 })
	if a := s.of(proto.TypeTermAsk)[0]; !strings.Contains(a, "This deletes data (") {
		t.Fatalf("ask = %s", a)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("the command ran before the answer")
	}
	tm.Answer(proto.TermAnswer{StreamID: termID, Run: false})
	tm.Input(termID, []byte("echo next-line\r"))
	termWait(t, "the next line", func() bool { return strings.Count(s.output(termID), "next-line\r\n") >= 2 })
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("Leave ran the command")
	}
	// Ran means "after-rm" printed on a line of its own: the typed line
	// itself ("... echo after-rm") can show twice when it is typed before
	// the prompt is drawn, which is no run (#1587).
	if ranAlone(s.output(termID), "after-rm") {
		t.Fatal("Leave ran the rest of the held line")
	}
	for _, c := range s.of(proto.TypeTermCommand) {
		if strings.Contains(c, "rm -rf") {
			t.Fatalf("a command left was recorded as run: %s", c)
		}
	}

	tm.Input(termID, []byte("rm -rf "+vol+"\r"))
	termWait(t, "the second ask", func() bool { return len(s.of(proto.TypeTermAsk)) == 2 })
	tm.Answer(proto.TermAnswer{StreamID: termID, Run: true})
	termWait(t, "the run", func() bool { _, err := os.Stat(vol); return os.IsNotExist(err) })
	termWait(t, "the record", func() bool {
		for _, c := range s.of(proto.TypeTermCommand) {
			if strings.Contains(c, "rm -rf") {
				return true
			}
		}
		return false
	})
	// A second answer is ignored: Run it anyway runs it once.
	tm.Answer(proto.TermAnswer{StreamID: termID, Run: true})
	if strings.Contains(s.output(termID), "6973;") {
		t.Fatal("the hook's sequence reached the person")
	}
}

// The server terminal's user is made once: a system user in the docker
// group, password locked, never sudo; a second start changes nothing.
func TestHostUserMadeOnce(t *testing.T) {
	var ran [][]string
	exists := false
	h := agent.HostUser{
		Lookup: func(name string) (*user.User, error) {
			if !exists {
				return nil, user.UnknownUserError(name)
			}
			return &user.User{Username: name, Uid: "998", Gid: "998", Name: "Stackstead terminal"}, nil
		},
		LookupGroup: func(string) (*user.Group, error) { return &user.Group{Name: "docker", Gid: "999"}, nil },
		Groups:      func(*user.User) ([]string, error) { return []string{"998"}, nil },
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			ran = append(ran, append([]string{name}, args...))
			if name == "useradd" {
				exists = true
			}
			return "", nil
		},
	}
	if err := h.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 2 || ran[0][0] != "useradd" || ran[1][0] != "usermod" || !slices.Contains(ran[1], "--lock") {
		t.Fatalf("ran %v", ran)
	}
	add := strings.Join(ran[0], " ")
	if !strings.Contains(add, "--system") || !strings.Contains(add, "--groups docker") || !strings.HasSuffix(add, " stackstead-term") {
		t.Fatalf("useradd = %q", add)
	}
	for _, c := range ran {
		if j := strings.Join(c, " "); strings.Contains(j, "sudo") || strings.Contains(j, "wheel") || strings.Contains(j, "passwd") {
			t.Fatalf("gave more than docker: %q", j)
		}
	}
	// A second start: the user exists and its groups are read from the
	// system, which the fake cannot answer, so usermod only adds docker.
	ran = nil
	if err := h.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range ran {
		if c[0] == "useradd" {
			t.Fatalf("made the user twice: %v", ran)
		}
	}
}

// #581: a user of that name that Stackstead didn't make is never changed.
func TestHostUserLeavesSomeoneElses(t *testing.T) {
	var ran []string
	h := agent.HostUser{
		Lookup:      func(name string) (*user.User, error) { return &user.User{Username: name, Uid: "1001"}, nil },
		LookupGroup: func(string) (*user.Group, error) { return &user.Group{Name: "docker", Gid: "999"}, nil },
		Groups:      func(*user.User) ([]string, error) { return nil, nil },
		Run: func(_ context.Context, name string, _ ...string) (string, error) {
			ran = append(ran, name)
			return "", nil
		},
	}
	if err := h.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "did not make it") {
		t.Fatalf("Ensure = %v", err)
	}
	if len(ran) != 0 {
		t.Fatalf("changed someone else's user: %v", ran)
	}
}

// #581: the control server's own account loses the docker group an earlier
// helper gave it; nobody else is touched.
func TestUndoControlDocker(t *testing.T) {
	cases := []struct {
		name string
		u    *user.User
		want bool
	}{
		{"the control account", &user.User{Username: "stackstead", HomeDir: "/var/lib/stackstead"}, true},
		{"the old terminal user", &user.User{Username: "stackstead", HomeDir: "/home/stackstead", Name: "Stackstead terminal"}, false},
		{"another stackstead user", &user.User{Username: "stackstead", HomeDir: "/home/stackstead"}, false},
	}
	for _, c := range cases {
		var ran [][]string
		h := agent.HostUser{
			Lookup:      func(string) (*user.User, error) { return c.u, nil },
			LookupGroup: func(string) (*user.Group, error) { return &user.Group{Name: "docker", Gid: "999"}, nil },
			Groups:      func(*user.User) ([]string, error) { return []string{"999"}, nil },
			Run: func(_ context.Context, name string, args ...string) (string, error) {
				ran = append(ran, append([]string{name}, args...))
				return "", nil
			},
		}
		if err := h.UndoControlDocker(context.Background()); err != nil {
			t.Fatal(err)
		}
		got := len(ran) == 1 && strings.Join(ran[0], " ") == "gpasswd --delete stackstead docker"
		if got != c.want {
			t.Fatalf("%s: ran %v", c.name, ran)
		}
	}
}

// Without Docker on the server yet, the user is made without the group.
func TestHostUserWithoutDocker(t *testing.T) {
	var add []string
	h := agent.HostUser{
		Lookup:      func(name string) (*user.User, error) { return nil, user.UnknownUserError(name) },
		LookupGroup: func(name string) (*user.Group, error) { return nil, user.UnknownGroupError(name) },
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			if name == "useradd" {
				add = args
			}
			return "", nil
		},
	}
	if err := h.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(add, "--groups") {
		t.Fatalf("useradd %v", add)
	}
}

// A terminal closed while it was still starting, or whose connection went
// meanwhile, never runs on.
func TestTermClosedWhileStartingNeverRuns(t *testing.T) {
	tm, d, s := termWorld("/bin/sh")
	gate := make(chan struct{})
	tm.Copies = func(ctx context.Context, id string) ([]proto.ContainerState, error) {
		<-gate
		return d.list(ctx, id)
	}
	done := make(chan struct{})
	go func() { openPart(tm, 0, ""); close(done) }()
	time.Sleep(20 * time.Millisecond)
	tm.Close(termID)
	close(gate)
	<-done
	if _, p := d.last(); p == nil || !p.isClosed() || tm.Count() != 0 || len(s.of(proto.TypeTermOpened)) != 0 {
		t.Fatal("a terminal closed while starting kept running")
	}

	tm, d, _ = termWorld("/bin/sh")
	tm.CloseAll()
	openPart(tm, 0, "")
	if _, p := d.last(); p == nil || !p.isClosed() || tm.Count() != 0 {
		t.Fatal("a terminal opened after the connection went kept running")
	}
}

// ranAlone says whether out holds word as a line of its own: what a
// command printed, never the command line that names it.
func ranAlone(out, word string) bool {
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if l == word {
			return true
		}
	}
	return false
}
