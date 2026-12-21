// Terminals on the helper's side (Phase 9). For each terminal stream the
// control server opens, the helper starts a shell with a terminal, either
// inside a running copy of an app's part (a docker exec, as the user the
// image says it runs as) or on the server itself (as the stackstead user),
// and copies bytes both ways as binary frames on its existing connection.
// Nothing opens on the server.
//
// The helper also watches two things the control server needs for the
// record: the terminal's echo (off at a password prompt, so those keys are
// never recorded), and, in bash, each command about to run, which a DEBUG
// trap writes into the output as a private escape sequence the helper takes
// out again before the person sees it.
//
// In bash the same hook holds a command the danger list stops (design 5.5):
// it waits on a named pipe the helper made for it, the helper asks the
// control server (TermAsk), and the person's answer (TermAnswer) runs the
// command once or drops it. A command the list lets through is answered at
// once, without asking.
package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/holdpipe"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/danger"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// TermProc is one running terminal: output to read, input to write, its
// size, and whether it echoes what is typed.
type TermProc interface {
	io.ReadWriter
	// Resize sets the terminal's size.
	Resize(cols, rows int) error
	// Echo reports whether typed keys are shown; false at a password
	// prompt (whole lines read with echo off). A line editor turns echo off
	// but shows keys itself, so it counts as echoing.
	Echo() (bool, error)
	// Close ends the shell and what it started in its terminal.
	Close() error
}

// TermSpec says what to start in a terminal.
type TermSpec struct {
	Container  string   // the copy to start it in; empty for the server itself
	User       string   // who it runs as ("" is the image's default)
	Cmd        []string // what to run
	Env        []string // added to the copy's own environment (KEY=value)
	Cols, Rows int
}

// TermDriver starts terminals inside copies: the Docker driver.
type TermDriver interface {
	// ImageUser is the user the copy's image says it runs as ("" for root).
	ImageUser(ctx context.Context, container string) (string, error)
	// ImageDir is the copy's working folder (its image's WORKDIR).
	ImageDir(ctx context.Context, container string) (string, error)
	// Fifo makes the hold pipe /tmp/name inside the copy, never resolving
	// a path inside the copy by name from the host (issue #539).
	Fifo(ctx context.Context, container, name string) (*holdpipe.Pipe, error)
	// HasPath reports whether a file exists inside the copy.
	HasPath(ctx context.Context, container, path string) bool
	// ExecTTY starts a command with a terminal inside the copy.
	ExecTTY(ctx context.Context, s TermSpec) (TermProc, error)
}

// HostUserName is the user a server terminal runs as. The helper makes it
// when it first starts. It is not "stackstead": that is the control server's
// own service account, which must never be given Docker (#581).
const HostUserName = "stackstead-term"

// redisConfigFile is where a Stackstead Redis keeps its password
// (databases.RedisConfigFile); redis-cli reads it from there, so the
// password is never on a command line or in the record.
const redisConfigFile = "/usr/local/etc/redis/stackstead.conf"

// EchoEvery is how often an open terminal's echo is checked, besides after
// each piece of output.
const EchoEvery = 200 * time.Millisecond

// Terminals runs the terminal streams of one connection to the control server.
type Terminals struct {
	// Copies lists a service's copies on this server (Driver.List); nil when
	// Docker is not available, so only the server terminal works.
	Copies func(ctx context.Context, serviceID string) ([]proto.ContainerState, error)
	// Docker starts terminals inside copies; nil without Docker.
	Docker TermDriver
	// Host starts a terminal on the server itself (HostShell).
	Host func(ctx context.Context, s TermSpec) (TermProc, error)
	// HostHas reports whether a file exists on the server; nil uses os.Stat.
	HostHas func(path string) bool
	// HostUser is who a server terminal runs as; empty means HostUserName.
	HostUser string
	// HostTmp is where a server terminal's hook pipe goes; empty is /tmp.
	HostTmp string
	// Send sends a message and Frame a terminal's bytes to the control server.
	Send  func(typ string, body any) error
	Frame func(id uint32, p []byte) error
	// EchoEvery is how often echo is checked; zero means EchoEvery.
	EchoEvery time.Duration

	mu       sync.Mutex
	open     map[uint32]*term
	starting map[uint32]bool // opening; false once closed before it started
	ended    bool            // CloseAll ran: the connection is gone
}

// term is one open terminal.
type term struct {
	id      uint32
	proc    TermProc
	marker  []byte // the bash hook's escape sequence, with this terminal's nonce
	pending []byte // output held back: the start of a hook sequence
	echoMu  sync.Mutex
	echo    bool
	done    chan struct{}
	once    sync.Once

	// The hook's pipe and what the danger list checks against; fifo is nil
	// when the hook does not hold.
	fifo   *holdpipe.Pipe
	check  danger.Context
	askMu  sync.Mutex
	asking *string // the command held until the person answers
}

// hookLine is one line the hook reported; wait means bash holds it until
// the helper answers through the pipe.
type hookLine struct {
	line string
	wait bool
}

// Open starts a terminal for a stream and copies its output back until it ends.
func (t *Terminals) Open(ctx context.Context, o proto.TermOpen) {
	t.mu.Lock()
	if t.starting == nil {
		t.starting = map[uint32]bool{}
	}
	t.starting[o.StreamID] = true
	t.mu.Unlock()
	spec, opened, reason, detail := t.prepare(ctx, o)
	if reason != "" {
		t.mu.Lock()
		delete(t.starting, o.StreamID)
		t.mu.Unlock()
		_ = t.Send(proto.TypeTermClose, proto.TermClose{StreamID: o.StreamID, Reason: reason, Detail: detail})
		return
	}
	nonce := newNonce()
	var fifo *holdpipe.Pipe
	if opened.Bash {
		spec.Env = append(spec.Env, "__SS_RC="+bashRC(nonce))
		if o.Hold {
			name := ".stackstead-term-" + nonce
			fifo = t.makeFifo(ctx, o, spec.Container, name)
			if fifo != nil {
				hold := "/tmp/" + name
				if o.Kind == proto.TermServer {
					hold = filepath.Join(cmpOr(t.HostTmp, "/tmp"), name)
				}
				spec.Env = append(spec.Env, "__SS_HOLD="+hold)
			}
		}
	}
	var proc TermProc
	var err error
	if o.Kind == proto.TermServer {
		if t.Host == nil {
			err = errors.New("this helper cannot open a terminal on the server")
		} else {
			proc, err = t.Host(ctx, spec)
		}
	} else {
		proc, err = t.Docker.ExecTTY(ctx, spec)
	}
	t.mu.Lock()
	wanted := t.starting[o.StreamID] && !t.ended
	delete(t.starting, o.StreamID)
	t.mu.Unlock()
	if err != nil {
		fifo.Close()
		_ = t.Send(proto.TypeTermClose, proto.TermClose{StreamID: o.StreamID, Reason: proto.TermEndFailed, Detail: err.Error()})
		return
	}
	// The pipe belongs to the shell's user, so only it (and root) can
	// answer; if it cannot be handed over, or was replaced, the hook does
	// not hold and the control server holds dangerous lines itself.
	if fifo != nil {
		gerr := fifo.Check()
		if pp, ok := proc.(interface{ PID() int }); ok {
			gerr = givePipe(fifo, pp.PID())
		}
		if gerr != nil {
			fifo.Close()
			fifo = nil
		}
	}
	opened.Hold = fifo != nil
	tm := &term{id: o.StreamID, proc: proc, marker: []byte(hookMarker(nonce)), echo: true, done: make(chan struct{}), fifo: fifo, check: checkContext(o, opened.Dir)}
	t.mu.Lock()
	// Closed while it was starting, or the connection went: it never runs.
	if !wanted || t.ended {
		t.mu.Unlock()
		tm.end()
		return
	}
	if t.open == nil {
		t.open = map[uint32]*term{}
	}
	t.open[o.StreamID] = tm
	t.mu.Unlock()
	_ = t.Send(proto.TypeTermOpened, opened)
	go t.watchEcho(tm)
	go t.pump(tm)
}

// prepare works out what to start and where, or why it cannot start.
func (t *Terminals) prepare(ctx context.Context, o proto.TermOpen) (spec TermSpec, opened proto.TermOpened, reason, detail string) {
	spec = TermSpec{Cols: o.Cols, Rows: o.Rows, Env: []string{"TERM=xterm-256color"}}
	opened = proto.TermOpened{StreamID: o.StreamID}
	if o.Kind == proto.TermServer {
		spec.User = cmpOr(t.HostUser, HostUserName)
		has := t.HostHas
		if has == nil {
			has = fileExists
		}
		switch {
		case has("/bin/bash"):
			spec.Cmd, opened.Bash = bashCmd("/bin/bash"), true
		case has("/bin/sh"):
			// sh reads no start file here: the prompt says who and where (#770).
			spec.Cmd = []string{"/bin/sh", "-i"}
			spec.Env = append(spec.Env, `PS1=$USER@`+hostname()+`:$PWD$ `)
		default:
			return spec, opened, proto.TermEndNoShell, ""
		}
		opened.As = spec.User
		return spec, opened, "", ""
	}
	if o.Kind != proto.TermPart {
		return spec, opened, proto.TermEndFailed, "unknown terminal kind " + o.Kind
	}
	if t.Docker == nil || t.Copies == nil {
		return spec, opened, proto.TermEndFailed, "this server cannot run apps (Docker is not available)"
	}
	list, err := t.Copies(ctx, o.ServiceID)
	if err != nil {
		return spec, opened, proto.TermEndFailed, err.Error()
	}
	var running []proto.ContainerState
	for _, c := range list {
		if c.State == "running" {
			running = append(running, c)
		}
	}
	if len(running) == 0 {
		return spec, opened, proto.TermEndNotRunning, ""
	}
	n := o.Copy
	if n < 1 || n > len(running) {
		n = 1
	}
	spec.Container = running[n-1].Name
	opened.Copy, opened.Of = n, len(running)
	// The image's own user, for every role; none named means root.
	user, err := t.Docker.ImageUser(ctx, spec.Container)
	if err != nil {
		return spec, opened, proto.TermEndFailed, err.Error()
	}
	spec.User = user
	opened.As = cmpOr(user, "root")
	if dir, err := t.Docker.ImageDir(ctx, spec.Container); err == nil && dir != "/" {
		opened.Dir = dir
	}
	switch o.Client {
	case proto.TermPsql:
		u, db := o.Database.PGUser(), o.Database.PGName()
		spec.Cmd = []string{"psql", "-U", u, "-d", db}
		opened.As = u
	case proto.TermMySQL:
		// As root, signed in with the [client] file the part has, so the
		// password is never typed or shown (#96).
		eng := proto.EngineMariaDB
		if o.Database != nil {
			eng = o.Database.Engine
		}
		spec.Cmd = []string{proto.MySQLClient(eng), "--defaults-extra-file=" + proto.MySQLClientFile, "--protocol=TCP",
			"-h", "127.0.0.1", "-P", strconv.Itoa(proto.MySQLPort)}
		opened.As = "root"
	case proto.TermClickHouse:
		// As the owner, signed in with the client file the part has, so the
		// password is never typed or shown (#715).
		spec.Cmd = []string{"clickhouse-client"}
		opened.As = proto.ClickHouseOwner
	case proto.TermRedis:
		if !t.Docker.HasPath(ctx, spec.Container, "/bin/sh") {
			return spec, opened, proto.TermEndNoShell, ""
		}
		spec.Cmd = []string{"/bin/sh", "-c", proto.RedisAuth(redisConfigFile) + `exec ` + proto.RedisCLIShell}
	default:
		switch {
		case t.Docker.HasPath(ctx, spec.Container, "/bin/bash"):
			spec.Cmd, opened.Bash = bashCmd("/bin/bash"), true
		case t.Docker.HasPath(ctx, spec.Container, "/usr/bin/bash"):
			spec.Cmd, opened.Bash = bashCmd("/usr/bin/bash"), true
		case t.Docker.HasPath(ctx, spec.Container, "/bin/sh"):
			spec.Cmd = []string{"/bin/sh"}
		default:
			return spec, opened, proto.TermEndNoShell, ""
		}
	}
	return spec, opened, "", ""
}

// pump copies a terminal's output to the control server, taking out the
// bash hook's commands, until the shell ends.
func (t *Terminals) pump(tm *term) {
	buf := make([]byte, 32<<10)
	for {
		n, err := tm.proc.Read(buf)
		if n > 0 {
			out, cmds := tm.scan(buf[:n])
			// Echo is checked before the output goes, so the control server
			// knows a password prompt is up before the person sees it.
			t.checkEcho(tm)
			for _, c := range cmds {
				if c.wait {
					t.decide(tm, c.line)
				} else if c.line != "" {
					_ = t.Send(proto.TypeTermCommand, proto.TermCommand{StreamID: tm.id, Line: c.line})
				}
			}
			if len(out) > 0 {
				if ferr := t.Frame(tm.id, out); ferr != nil {
					break
				}
			}
		}
		if err != nil {
			break
		}
	}
	if rest := tm.flush(); len(rest) > 0 {
		_ = t.Frame(tm.id, rest)
	}
	if t.forget(tm.id) {
		tm.end()
		_ = t.Send(proto.TypeTermClose, proto.TermClose{StreamID: tm.id, Reason: proto.TermEndExited})
	}
}

// watchEcho checks the terminal's echo every EchoEvery while it is open, so
// a prompt that turns echo off without printing anything is still seen.
func (t *Terminals) watchEcho(tm *term) {
	every := t.EchoEvery
	if every == 0 {
		every = EchoEvery
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-tm.done:
			return
		case <-tick.C:
			t.checkEcho(tm)
		}
	}
}

// checkEcho tells the control server when the echo setting changed.
func (t *Terminals) checkEcho(tm *term) {
	on, err := tm.proc.Echo()
	if err != nil {
		return // the shell is ending; nothing more is typed into it
	}
	tm.echoMu.Lock()
	changed := on != tm.echo
	tm.echo = on
	tm.echoMu.Unlock()
	if changed {
		_ = t.Send(proto.TypeTermEcho, proto.TermEcho{StreamID: tm.id, On: on})
	}
}

// decide answers a command bash holds: one the danger list lets through
// runs at once; a stopped one waits for the person (TermAsk, then Answer).
func (t *Terminals) decide(tm *term, line string) {
	what, bad := danger.Check(line, tm.check)
	if !bad || tm.fifo == nil {
		_ = tm.fifo.Answer(true)
		if line != "" {
			_ = t.Send(proto.TypeTermCommand, proto.TermCommand{StreamID: tm.id, Line: line})
		}
		return
	}
	tm.askMu.Lock()
	tm.asking = &line
	tm.askMu.Unlock()
	_ = t.Send(proto.TypeTermAsk, proto.TermAsk{StreamID: tm.id, Line: line, Words: what})
}

// Answer runs or drops the command a terminal's hook holds, once. The
// command is recorded as run only when it runs.
func (t *Terminals) Answer(a proto.TermAnswer) {
	tm := t.get(a.StreamID)
	if tm == nil {
		return
	}
	tm.askMu.Lock()
	line := tm.asking
	tm.asking = nil
	tm.askMu.Unlock()
	if line == nil {
		return
	}
	// A pipe that was replaced is answered "no" and fails: the command
	// neither runs nor is recorded.
	if err := tm.fifo.Answer(a.Run); err == nil && a.Run {
		_ = t.Send(proto.TypeTermCommand, proto.TermCommand{StreamID: tm.id, Line: *line})
	}
}

// makeFifo makes the hook's pipe for a terminal, or returns nil when it
// cannot (no /tmp in the image, /tmp is a link, not root): the hook then
// does not hold.
func (t *Terminals) makeFifo(ctx context.Context, o proto.TermOpen, container, name string) *holdpipe.Pipe {
	var p *holdpipe.Pipe
	var err error
	if o.Kind == proto.TermServer {
		p, err = holdpipe.Make(cmpOr(t.HostTmp, "/tmp"), ".", name)
	} else {
		p, err = t.Docker.Fifo(ctx, container, name)
	}
	if err != nil {
		return nil
	}
	return p
}

// checkContext is what the hook's commands are checked against.
func checkContext(o proto.TermOpen, dir string) danger.Context {
	c := danger.Context{Client: danger.ClientShell, AppDir: dir, Server: o.Kind == proto.TermServer}
	for _, p := range o.Protect {
		c.Volumes = append(c.Volumes, danger.Path{Name: p.Name, Path: p.Path, Size: p.Size})
	}
	return c
}

// Input writes what the person typed into a terminal.
func (t *Terminals) Input(id uint32, p []byte) {
	tm := t.get(id)
	if tm == nil {
		return
	}
	// A key typed right after a prompt turned echo off must not slip
	// through as recorded: check before it goes in.
	t.checkEcho(tm)
	if _, err := tm.proc.Write(p); err != nil && t.forget(id) {
		tm.end()
		_ = t.Send(proto.TypeTermClose, proto.TermClose{StreamID: id, Reason: proto.TermEndExited})
	}
}

// Resize sets a terminal's size.
func (t *Terminals) Resize(r proto.TermResize) {
	if tm := t.get(r.StreamID); tm != nil && r.Cols > 0 && r.Rows > 0 {
		_ = tm.proc.Resize(r.Cols, r.Rows)
	}
}

// Close ends a terminal the control server closed, even one still starting.
func (t *Terminals) Close(id uint32) {
	t.mu.Lock()
	if _, ok := t.starting[id]; ok {
		t.starting[id] = false
	}
	t.mu.Unlock()
	if tm := t.get(id); tm != nil && t.forget(id) {
		tm.end()
	}
}

// CloseAll ends every terminal: the connection to the control server
// dropped, and nobody may keep typing into a shell nobody records.
func (t *Terminals) CloseAll() {
	t.mu.Lock()
	open := t.open
	t.open = nil
	t.ended = true
	t.mu.Unlock()
	for _, tm := range open {
		tm.end()
	}
}

// Count is how many terminals are open.
func (t *Terminals) Count() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.open)
}

func (t *Terminals) get(id uint32) *term {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.open[id]
}

// forget drops a terminal, reporting whether it was still open.
func (t *Terminals) forget(id uint32) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.open[id]; !ok {
		return false
	}
	delete(t.open, id)
	return true
}

// end stops the terminal's process once.
func (tm *term) end() {
	tm.once.Do(func() {
		close(tm.done)
		_ = tm.proc.Close()
		tm.fifo.Close()
	})
}

// hookMarker starts the escape sequence the bash hook writes before each
// command. It is an OSC sequence, which terminals ignore when they do not
// know it, so a marker that slips through shows nothing.
func hookMarker(nonce string) string { return "\x1b]6973;" + nonce + ";" }

// scan takes the hook's commands out of a piece of output. A sequence split
// across reads is held back until the rest arrives.
func (tm *term) scan(p []byte) (out []byte, cmds []hookLine) {
	b := append(tm.pending, p...)
	tm.pending = nil
	for {
		i := bytes.Index(b, tm.marker)
		if i < 0 {
			k := heldPrefix(b, tm.marker)
			out = append(out, b[:len(b)-k]...)
			if k > 0 {
				tm.pending = append([]byte(nil), b[len(b)-k:]...)
			}
			return out, cmds
		}
		out = append(out, b[:i]...)
		rest := b[i+len(tm.marker):]
		j := bytes.IndexByte(rest, '\a')
		if j < 0 {
			if len(rest) > 64<<10 { // not a hook line after all: let it through
				return append(out, b[i:]...), cmds
			}
			tm.pending = append([]byte(nil), b[i:]...)
			return out, cmds
		}
		// The hook writes "w;" before a line it holds, "r;" before one it
		// only reports. A held line is always answered, even an empty one.
		body := string(rest[:j])
		switch {
		case strings.HasPrefix(body, "w;"):
			cmds = append(cmds, hookLine{line: strings.TrimSpace(body[2:]), wait: true})
		default:
			body = strings.TrimPrefix(body, "r;")
			if line := strings.TrimSpace(body); line != "" {
				cmds = append(cmds, hookLine{line: line})
			}
		}
		b = rest[j+1:]
	}
}

// flush returns output still held back when the terminal ends.
func (tm *term) flush() []byte {
	p := tm.pending
	tm.pending = nil
	return p
}

// heldPrefix is how many bytes at the end of b could start marker. A lone
// ESC is not held, so a key like Esc in an editor is never delayed.
func heldPrefix(b, marker []byte) int {
	for k := min(len(marker)-1, len(b)); k >= 2; k-- {
		if bytes.Equal(b[len(b)-k:], marker[:k]) {
			return k
		}
	}
	return 0
}

// bashCmd starts an interactive bash with the hook as its rc file. The rc
// comes in an environment variable through process substitution, so nothing
// is written into the copy.
// hostname is this server's name, for a prompt sh cannot work out itself.
func hostname() string {
	h, _ := os.Hostname()
	return cmpOr(h, "server")
}

func bashCmd(bash string) []string {
	return []string{bash, "-c", `exec ` + bash + ` --rcfile <(printf '%s' "$__SS_RC") -i`}
}

// bashRC is the rc file of a bash terminal: the usual start files, then the
// hook. The hook writes the command line about to run (from history, so it
// is the whole line after editing and history expansion) as an escape
// sequence the helper reads and removes. It looks once per line, at the
// first command after a prompt, and writes only when history has a new
// line, so an empty Enter, the prompt's own commands and the commands of a
// loop record nothing extra.
func bashRC(nonce string) string {
	return `unset __SS_RC
[ -r /etc/bash.bashrc ] && . /etc/bash.bashrc
[ -r /etc/bashrc ] && . /etc/bashrc
[ -r ~/.bashrc ] && . ~/.bashrc
case $PS1 in ''|'\s-\v\$ ') PS1='\u@\h:\w\$ ' ;; esac
HISTCONTROL=
HISTIGNORE=
set -o history
__ss_n=` + nonce + `
__ss_h=$__SS_HOLD
unset __SS_HOLD
__ss_ready=
__ss_seen=
__ss_skip=
__ss_prompt() { __ss_seen=$(HISTTIMEFORMAT= builtin history 1); __ss_ready=1; __ss_skip=; }
__ss_debug() {
  [ ${#FUNCNAME[@]} -gt 1 ] && return 0
  case $BASH_COMMAND in __ss_prompt*) return 0 ;; esac
  [ -n "$__ss_skip" ] && return 1
  [ -n "$__ss_ready" ] || return 0
  __ss_ready=
  local l a f
  l=$(HISTTIMEFORMAT= builtin history 1)
  [ "$l" = "$__ss_seen" ] && return 0
  [[ $l =~ ^[[:space:]]*[0-9]+\*?[[:space:]]+(.*)$ ]] && l=${BASH_REMATCH[1]}
  l=${l//[$'\a\e']/}
  if [ -n "$__ss_h" ] && [ -p "$__ss_h" ] && { exec {f}<>"$__ss_h"; } 2>/dev/null; then
    printf '\033]6973;%s;w;%s\a' "$__ss_n" "$l" >/dev/tty 2>/dev/null
    a=
    IFS= read -r -t 900 -u "$f" a
    exec {f}<&-
    [ "$a" = y ] && return 0
    __ss_skip=1
    return 1
  fi
  printf '\033]6973;%s;r;%s\a' "$__ss_n" "$l" >/dev/tty 2>/dev/null
  return 0
}
shopt -s extdebug
PROMPT_COMMAND="${PROMPT_COMMAND:+$PROMPT_COMMAND;}__ss_prompt"
trap '__ss_debug' DEBUG
`
}

// newNonce makes a terminal's private marker, so other output cannot pass
// for the hook by chance.
func newNonce() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// fileExists reports whether path exists on this machine.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// cmpOr returns a unless it is empty, else b.
func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
