// Tests for recording a terminal's lines (Phase 9, task 3): every line as
// typed, what bash ran, nothing typed at a password prompt, no secret
// value, no output, and full-screen programs kept to their start line.
package terminals_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// lines are the recorded lines of a session, "how: line", in order.
func (w *world) lines(t *testing.T, s *terminals.Session) []string {
	t.Helper()
	rows, err := w.pool.Query(context.Background(), `select action, detail from activity
		where action in ('terminal.line', 'terminal.hook-stopped') and detail->>'session' = $1 order by id`, s.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var action string
		var d map[string]any
		_ = rows.Scan(&action, &d)
		if action == "terminal.hook-stopped" {
			out = append(out, "notice")
			continue
		}
		out = append(out, d["how"].(string)+": "+d["line"].(string))
	}
	return out
}

// settled waits until the session has n recorded lines.
func (w *world) settled(t *testing.T, s *terminals.Session, n int) []string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		got := w.lines(t, s)
		if len(got) >= n || time.Now().After(deadline) {
			time.Sleep(30 * time.Millisecond) // nothing more should come
			return w.lines(t, s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (w *world) helperSays(s *terminals.Session, typ string, body any) {
	raw, _ := json.Marshal(body)
	w.m.Handle(context.Background(), w.server, proto.Envelope{V: proto.Version, Type: typ, Body: raw})
}

func (w *world) typeIn(s *terminals.Session, keys ...string) {
	for _, k := range keys {
		_ = s.Input(context.Background(), k)
	}
}

func equal(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("recorded:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestLineAsTypedRecorded(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s, "l", "s", "\r", "\r", "cat app.js\r")
	equal(t, w.settled(t, s, 2), "typed: ls", "typed: cat app.js")
	act := w.activity(t)
	if !strings.Contains(act, "terminal.line: Typed in the terminal in web of Shop (production) on apps-01: ls") {
		t.Fatalf("activity = %s", act)
	}
}

func TestBackspaceApplied(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s, "lsx\x7f\r", "rm -rf build\x15echo hi\r", "git push origin\x17main\r", "sleep 100\x03")
	equal(t, w.settled(t, s, 3), "typed: ls", "typed: echo hi", "typed: git push main")
}

// Review Focus 3: a line brought back with the up arrow is recorded as the
// keys typed, and bash's own record shows what really ran.
func TestUpArrowRecordedAsKeys(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.helperSays(s, proto.TypeTermOpened, proto.TermOpened{StreamID: s.Stream, Bash: true})
	w.typeIn(s, "\x1b[A", " --force\r")
	w.helperSays(s, proto.TypeTermCommand, proto.TermCommand{StreamID: s.Stream, Line: "rm -rf /app/storage --force"})
	equal(t, w.settled(t, s, 2), "typed: (recalled line) --force", "ran: rm -rf /app/storage --force")
}

// Review Focus 2: what is typed while the terminal does not echo (a
// password prompt) is never recorded.
func TestNoEchoNotRecorded(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s, "passwd\r")
	w.helperSays(s, proto.TypeTermEcho, proto.TermEcho{StreamID: s.Stream, On: false})
	w.typeIn(s, "s3cret-Pa55\r", "s3cret-Pa55\r")
	w.helperSays(s, proto.TypeTermEcho, proto.TermEcho{StreamID: s.Stream, On: true})
	w.typeIn(s, "whoami\r")
	equal(t, w.settled(t, s, 2), "typed: passwd", "typed: whoami")
	if strings.Contains(w.activity(t), "s3cret") {
		t.Fatal("a password reached Activity")
	}
}

// The values of the app's secret variables are hidden, in both records.
func TestSecretValueMasked(t *testing.T) {
	w := setup(t)
	w.must(t, w.people[tenancy.RoleOwner], "variable.set", map[string]any{"environmentId": w.env, "serviceId": w.web,
		"name": "STRIPE_KEY", "value": "tok_fixture_abcdef123456", "secret": true})
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s, "curl -u tok_fixture_abcdef123456: https://api.stripe.com\r")
	w.helperSays(s, proto.TypeTermCommand, proto.TermCommand{StreamID: s.Stream, Line: "export PASSWORD=hunter22"})
	got := w.settled(t, s, 2)
	if strings.Contains(strings.Join(got, "\n"), "tok_fixture_abcdef123456") || strings.Contains(strings.Join(got, "\n"), "hunter22") {
		t.Fatalf("a secret reached Activity: %v", got)
	}
	equal(t, got, "typed: curl -u [hidden]: https://api.stripe.com", "ran: export PASSWORD=[hidden]")
}

func TestRanFromHook(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.helperSays(s, proto.TypeTermCommand, proto.TermCommand{StreamID: s.Stream, Line: "ls -la"})
	equal(t, w.settled(t, s, 1), "ran: ls -la")
	if !strings.Contains(w.activity(t), "Ran in the terminal in web of Shop (production) on apps-01: ls -la") {
		t.Fatal(w.activity(t))
	}
}

// In bash, typed lines with no command from the hook (trap - DEBUG, exec
// sh) give one notice, once.
func TestHookQuietNoticeOnce(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.helperSays(s, proto.TypeTermOpened, proto.TermOpened{StreamID: s.Stream, Bash: true})
	w.typeIn(s, "ls\r")
	w.helperSays(s, proto.TypeTermCommand, proto.TermCommand{StreamID: s.Stream, Line: "ls"})
	w.typeIn(s, "trap - DEBUG\r", "rm a\r", "rm b\r", "rm c\r", "rm d\r")
	equal(t, w.settled(t, s, 8), "typed: ls", "ran: ls", "typed: trap - DEBUG", "typed: rm a", "typed: rm b", "notice", "typed: rm c", "typed: rm d")
	if !strings.Contains(w.activity(t), terminals.HookStoppedWords) {
		t.Fatal("no notice in Activity")
	}
	// A shell without the hook (sh) never gives the notice.
	s2, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s2, "a\r", "b\r", "c\r", "d\r")
	equal(t, w.settled(t, s2, 4), "typed: a", "typed: b", "typed: c", "typed: d")
}

func TestFullScreenOnlyStartLine(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s, "vim app.js\r")
	w.m.Frame(w.server, s.Stream, []byte("\x1b[?10"))
	w.m.Frame(w.server, s.Stream, []byte("49h\x1b[H~\r\n~"))
	w.typeIn(s, "ihello\r", "world\x1b", ":wq\r")
	w.m.Frame(w.server, s.Stream, []byte("\x1b[?1049l$ "))
	w.typeIn(s, "ls\r")
	equal(t, w.settled(t, s, 2), "typed: vim app.js", "typed: ls")
}

func TestOutputNeverRecorded(t *testing.T) {
	w := setup(t)
	s, _ := w.open(tenancy.RoleDeveloper, w.part())
	w.typeIn(s, "cat .env\r")
	go w.m.Frame(w.server, s.Stream, []byte("DATABASE_URL=postgres://app:topsecret@db/app\r\n"))
	select {
	case <-s.Events():
	case <-time.After(2 * time.Second):
		t.Fatal("no output")
	}
	s.End(terminals.EndEnd)
	time.Sleep(50 * time.Millisecond)
	if act := w.activity(t); strings.Contains(act, "topsecret") || strings.Contains(act, "DATABASE_URL") {
		t.Fatalf("output reached Activity: %s", act)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from information_schema.columns where table_name = 'terminal_sessions' and column_name in ('output', 'input')`).Scan(&n)
	if n != 0 {
		t.Fatal("the session table keeps input or output")
	}
}

// A server terminal hides the secrets of every part on the server.
func TestServerTerminalHidesEveryPartsSecrets(t *testing.T) {
	w := setup(t)
	w.must(t, w.people[tenancy.RoleOwner], "variable.set", map[string]any{"environmentId": w.env, "serviceId": w.web,
		"name": "API_TOKEN", "value": "tok-0123456789abcdef", "secret": true})
	s, _ := w.open(tenancy.RoleOwner, w.srv())
	w.typeIn(s, "docker exec web env | grep tok-0123456789abcdef\r")
	got := w.settled(t, s, 1)
	equal(t, got, "typed: docker exec web env | grep [hidden]")
}
