// Recording a terminal's lines in Activity (Phase 9, task 3). Two records,
// side by side:
//
//   - typed: every line as typed, the input up to each Enter, from every
//     session, read by a small line editor over the keys (printable keys,
//     Backspace, Ctrl+U, Ctrl+W, Ctrl+C; an arrow up or down marks the line
//     as recalled, since the line it brings back is on the server, not in
//     the keys). This is what makes "Everything typed is in Activity" true
//     whatever the shell.
//   - ran: in bash, the command bash is about to run, from the hook the
//     helper adds, so the record shows what really ran after line editing.
//
// Never recorded: output; keys typed while the terminal does not echo (a
// password prompt, which the helper reports); and the values of the app's
// secret variables, hidden with the same cleaner as logs. Inside a
// full-screen program (vim, top) keys are not split into lines: the line
// that started it is the record.
package terminals

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/danger"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// How a line was read, in its Activity details. A stopped line is one the
// danger list held before it ran (task 4).
const (
	LineTyped   = "typed"
	LineRan     = "ran"
	LineStopped = "stopped"
)

// Recalled starts a line brought back with the arrow keys: the keys say
// only that a line was recalled, not which.
const Recalled = "(recalled line)"

// HookStoppedWords is Activity's notice when bash's record goes quiet.
const HookStoppedWords = "Recording of the commands that ran stopped in this session; lines as typed are still recorded."

// hookQuietAfter is how many typed lines without a ran command make the
// hook count as switched off.
const hookQuietAfter = 3

// maxLine is the longest line kept in Activity; the rest is cut.
const maxLine = 2000

// recorder reads one session's keys into lines and records them. Keys come
// from the browser, output and the helper's reports from the helper's
// connection, so it is locked.
type recorder struct {
	mu       sync.Mutex
	done     <-chan struct{}
	line     []rune
	recalled bool
	hidden   bool // a key of this line was typed while echo was off
	esc      []byte
	echoOff  bool
	full     bool   // a full-screen program is up
	tail     []byte // the end of the last output, for a split screen switch
	bash     bool   // the session has the hook
	quiet    int    // typed lines since the last ran command
	told     bool   // the hook-stopped notice was recorded
	clean    func(string) string
	out      chan recordEntry

	// The danger check (task 4): what lines are checked against; whether
	// bash's hook holds dangerous commands itself; psql lines kept until a
	// statement ends with ";".
	check danger.Context
	holds bool
	sql   []string
}

// held is a typed line the danger list stops: its Enter waits for the
// person. sqlBefore is the psql statement as it was before this line.
type held struct {
	line      string
	what      string
	sqlBefore []string
}

// recordEntry is one Activity entry to write, in order.
type recordEntry struct {
	how  string
	line string
}

// newRecorder starts a session's recorder; its entries are written in order
// by a goroutine until done closes.
func (m *Manager) newRecorder(s *Session) *recorder {
	r := &recorder{done: s.done, clean: func(string) string { return lineHidden }, out: make(chan recordEntry, 256)}
	go m.writeRecords(s, r)
	return r
}

// writeRecords writes a session's lines to Activity, in the order they
// came, until the session ends and nothing is left.
func (m *Manager) writeRecords(s *Session, r *recorder) {
	for {
		select {
		case e := <-r.out:
			m.writeLine(s, e)
		case <-s.done:
			for {
				select {
				case e := <-r.out:
					m.writeLine(s, e)
				default:
					return
				}
			}
		}
	}
}

func (m *Manager) writeLine(s *Session, e recordEntry) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var summary string
	action := "terminal.line"
	switch e.how {
	case LineTyped:
		summary = "Typed in the terminal " + s.Info.where() + ": " + e.line
	case LineRan:
		summary = "Ran in the terminal " + s.Info.where() + ": " + e.line
	case LineStopped:
		summary = "Stopped before it ran in the terminal " + s.Info.where() + ": " + e.line
	default:
		action = "terminal.hook-stopped"
		summary = HookStoppedWords
	}
	detail := map[string]any{"session": s.ID.String()}
	if e.how != "" {
		detail["how"], detail["line"] = e.how, e.line
	}
	entry := actions.Followup(action, s.call, activity.Entry{Summary: summary, TargetKind: targetKind(s.Info), TargetID: targetID(s.Info), Detail: detail})
	if err := activity.Insert(ctx, m.Pool, entry); err != nil {
		m.Logf("terminals: could not record a line of session %s: %v", s.ID, err)
	}
}

// cleanerFor loads what hides secrets in a session's lines: the part's own
// secret values (and its linked databases'), or, on a server, those of
// every part that runs there. If they cannot be loaded, lines are recorded
// without their text rather than risk a secret.
func (m *Manager) cleanerFor(ctx context.Context, i Info) func(string) string {
	if m.Box == nil {
		return func(string) string { return lineHidden }
	}
	var ids []uuid.UUID
	if i.Kind == proto.TermPart {
		ids = []uuid.UUID{i.ServiceID}
	} else {
		rows, err := m.Pool.Query(ctx, `select s.id from services s join environments e on e.id = s.environment_id
			where s.workspace_id = $1 and e.server_id = $2`, i.WorkspaceID, i.ServerID)
		if err != nil {
			return func(string) string { return lineHidden }
		}
		// A list cut short would leave some parts' secrets in clear.
		if ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
			m.Logf("terminals: could not list the parts whose secrets to hide in %s: %v", i.where(), err)
			return func(string) string { return lineHidden }
		}
	}
	var fns []func(string) string
	for _, id := range ids {
		fn, err := variables.CleanerFor(ctx, m.Pool, m.Box, i.WorkspaceID, id)
		if err != nil {
			m.Logf("terminals: could not load the secrets to hide in %s: %v", i.where(), err)
			return func(string) string { return lineHidden }
		}
		fns = append(fns, fn)
	}
	if len(fns) == 0 {
		fns = append(fns, variables.CleanerOf(nil)) // no part yet: what looks like a secret is still hidden
	}
	return func(s string) string {
		for _, fn := range fns {
			s = fn(s)
		}
		return s
	}
}

// lineHidden stands for a line whose secrets could not be checked.
const lineHidden = "[line not shown: the app's secrets could not be loaded to hide them]"

// keys reads what the person typed and records each finished line. It
// stops at the Enter of a line the danger list stops: n is how many bytes
// come before that Enter, which is not read yet; otherwise n is len(p).
func (r *recorder) keys(p []byte) (n int, stop *held) {
	r.mu.Lock()
	defer r.mu.Unlock()
	start := len(p)
	for len(p) > 0 {
		c := p[0]
		if r.esc != nil {
			r.esc = append(r.esc, c)
			p = p[1:]
			r.escape()
			continue
		}
		switch {
		case c == 0x1b:
			r.esc = []byte{c}
		case c == '\r' || c == '\n':
			if h := r.enter(); h != nil {
				return start - len(p), h
			}
		case c == 0x7f || c == 0x08: // Backspace
			if !r.full && len(r.line) > 0 {
				r.line = r.line[:len(r.line)-1]
			}
		case c == 0x15: // Ctrl+U clears the line
			r.reset()
		case c == 0x17: // Ctrl+W removes the last word
			r.dropWord()
		case c == 0x03: // Ctrl+C gives the line up (in psql, the statement too)
			r.reset()
			r.sql = nil
		case c < 0x20:
			// Other control keys (Tab, Ctrl+A ...) move or complete on the
			// server; the record keeps the keys that are text.
		default:
			ch, n := utf8.DecodeRune(p)
			if !r.full {
				r.line = append(r.line, ch)
				if r.echoOff {
					r.hidden = true
				}
			}
			p = p[n:]
			continue
		}
		p = p[1:]
	}
	return start, nil
}

// escape reads an escape sequence; an arrow up or down recalls a line.
func (r *recorder) escape() {
	e := r.esc
	switch {
	case len(e) == 2 && e[1] != '[' && e[1] != 'O':
		r.esc = nil // Alt+key
	case len(e) >= 3 && e[len(e)-1] >= 0x40 && e[len(e)-1] <= 0x7e:
		if !r.full && (bytes.Equal(e, []byte("\x1b[A")) || bytes.Equal(e, []byte("\x1b[B")) ||
			bytes.Equal(e, []byte("\x1bOA")) || bytes.Equal(e, []byte("\x1bOB"))) {
			// The line on screen is now one from history: keep only that.
			r.line, r.recalled = nil, true
		}
		r.esc = nil
	case len(e) > 32:
		r.esc = nil
	}
}

// enter finishes a line, and returns it when the danger list stops it.
func (r *recorder) enter() *held {
	if r.full {
		r.reset()
		return nil
	}
	raw := strings.TrimSpace(string(r.line))
	recalled, hidden := r.recalled, r.hidden || r.echoOff
	// The control server checks a typed line itself unless bash's hook
	// holds commands and answered for the line before (it is not off).
	checkTyped := !r.holds || r.quiet > 0
	r.reset()
	if hidden || raw == "" && !recalled {
		return nil
	}
	text := raw
	if recalled {
		text = strings.TrimSpace(Recalled + " " + raw)
	}
	r.send(LineTyped, text)
	if r.bash {
		r.quiet++
		if r.quiet >= hookQuietAfter && !r.told {
			r.told = true
			r.put(recordEntry{})
		}
	}
	if recalled {
		return nil // the keys do not say which line came back; the hook does
	}
	return r.danger(raw, checkTyped)
}

// danger checks a finished typed line. psql runs a statement only once it
// ends with ";" (or a line is a backslash command), so lines are kept until
// then and the whole statement is checked.
func (r *recorder) danger(line string, checkTyped bool) *held {
	h := &held{line: line}
	if r.check.Client == danger.ClientPsql {
		h.sqlBefore = r.sql
		r.sql = append(append([]string(nil), r.sql...), line)
		if !strings.HasSuffix(line, ";") && !strings.HasPrefix(line, `\`) {
			return nil
		}
		h.line = strings.Join(r.sql, "\n")
		r.sql = nil
	} else if !checkTyped {
		return nil
	}
	what, bad := danger.Check(h.line, r.check)
	if !bad {
		return nil
	}
	h.what = what
	return h
}

// left puts back what the person left: in psql, the statement as it was
// before the stopped line (psql still holds it).
func (r *recorder) left(h *held) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.check.Client == danger.ClientPsql {
		r.sql = h.sqlBefore
	}
}

// stopped records a line the danger list held.
func (r *recorder) stopped(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.send(LineStopped, line)
}

// opened takes what the helper said about the terminal it started.
func (r *recorder) opened(o proto.TermOpened) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bash, r.holds = o.Bash, o.Bash && o.Hold
	if o.Dir != "" {
		r.check.AppDir = o.Dir
	}
}

// setCheck sets what lines are checked against.
func (r *recorder) setCheck(c danger.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.check = c
}

// checkContext is what lines are checked against, for the hook's asks.
func (r *recorder) checkContext() danger.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.check
}

// ran records a command bash said it is about to run.
func (r *recorder) ran(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.quiet = 0
	r.send(LineRan, line)
}

// setEcho keeps whether the terminal echoes, as the helper reported it.
func (r *recorder) setEcho(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.echoOff = !on
}

// setClean sets what hides secrets in lines.
func (r *recorder) setClean(fn func(string) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clean = fn
}

// cleaned is line with the app's secret values hidden.
func (r *recorder) cleaned(line string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.clean(line)
}

func (r *recorder) send(how, line string) {
	line = r.clean(line)
	if len(line) > maxLine {
		line = strings.ToValidUTF8(line[:maxLine], "") + " ..."
	}
	r.put(recordEntry{how: how, line: line})
}

func (r *recorder) put(e recordEntry) {
	select {
	case r.out <- e:
	case <-r.done:
	}
}

func (r *recorder) reset() {
	r.line, r.recalled, r.hidden = nil, false, false
}

func (r *recorder) dropWord() {
	i := len(r.line)
	for i > 0 && r.line[i-1] == ' ' {
		i--
	}
	for i > 0 && r.line[i-1] != ' ' {
		i--
	}
	r.line = r.line[:i]
}

// Screen switches: a full-screen program turns to the other screen and back.
var (
	screenOn  = [][]byte{[]byte("\x1b[?1049h"), []byte("\x1b[?1047h"), []byte("\x1b[?47h")}
	screenOff = [][]byte{[]byte("\x1b[?1049l"), []byte("\x1b[?1047l"), []byte("\x1b[?47l")}
)

// output watches the terminal's output for a full-screen program starting
// or ending. Output itself is never kept.
func (r *recorder) output(p []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := append(r.tail, p...)
	on, off := lastIndex(b, screenOn), lastIndex(b, screenOff)
	switch {
	case on > off:
		r.full = true
	case off > on:
		r.full = false
		r.reset()
	}
	if len(b) > 8 {
		b = b[len(b)-8:]
	}
	r.tail = append([]byte(nil), b...)
}

func lastIndex(b []byte, seqs [][]byte) int {
	at := -1
	for _, s := range seqs {
		at = max(at, bytes.LastIndex(b, s))
	}
	return at
}
