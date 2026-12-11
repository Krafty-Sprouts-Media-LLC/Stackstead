// Tests for the #1286 review (#716): a value copied from .env.example is not
// the app's own mail, and a deploy that fills fewer mail names than the one
// before, for a part with the switch on, says so and names what blocks it.
package notify_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// ownExample sets a variable as Add an app copies it from .env.example.
func (w *appWorld) ownExample(t *testing.T, name string, shared bool) {
	t.Helper()
	var svc any = w.svc
	if shared {
		svc = nil
	}
	if _, err := w.pool.Exec(context.Background(), `insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed, live, live_value_sealed)
		values ($1, $2, $3, $4, $5, '{"version":1,"fromExample":true}', 'x', '{"version":1,"fromExample":true}', 'x')`, uuid.New(), w.ws, w.env, svc, name); err != nil {
		t.Fatal(err)
	}
}

// deployed records a succeeded deploy of the part, minutes after now, that
// filled names (nil: a deploy from before Stackstead recorded them).
func (w *appWorld) deployed(t *testing.T, minutes int, names []string) {
	t.Helper()
	part := map[string]any{"image": "node", "tag": "1"}
	if names != nil {
		part["automatic"] = names
	}
	snap, _ := json.Marshal(map[string]any{w.svc.String(): part})
	at := time.Now().Add(time.Duration(minutes) * time.Minute)
	if _, err := w.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, snapshot, created_at, started_at, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'succeeded', $5, $6, $6, $6)`, uuid.New(), w.ws, w.env, w.svc, snap, at); err != nil {
		t.Fatal(err)
	}
}

// resolved is what Resolve gives with these names filled by Stackstead.
func resolved(names ...string) variables.Resolved {
	r := variables.Resolved{Env: map[string]string{}, Sources: map[string]variables.Source{"APP_KEY": variables.FromService}}
	for _, n := range names {
		r.Env[n], r.Sources[n] = "x", variables.FromAutomatic
	}
	return r
}

var nodeFilled = []string{"EMAIL_FROM", "MAIL_FROM", "SMTP_FROM", "SMTP_HOST", "SMTP_PASS", "SMTP_PASSWORD", "SMTP_PORT", "SMTP_USER"}

// Imported apps whose example lists SMTP_PASSWORD, EMAIL_HOST_USER or
// MAIL_SERVER still get the workspace's mail: a copied example value is not
// their own (#1286 review, point 1). One a person typed still is.
func TestAppMailExampleValueIsNotOwn(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.ownExample(t, "SMTP_PASSWORD", false)
	w.ownExample(t, "EMAIL_HOST_USER", false)
	w.ownExample(t, "MAIL_SERVER", true)
	out := w.fill(t)
	for _, n := range nodeFilled {
		if out[n].Value == "" {
			t.Fatalf("%s not filled: %v", n, out)
		}
	}
	// The example's server and login are left empty: the apps' password
	// never goes to the example's server.
	if len(out) != len(nodeFilled)+2 || out["MAIL_SERVER"].Value != "" || out["EMAIL_HOST_USER"].Value != "" {
		t.Fatalf("filled %v", out)
	}
	if own, err := notify.OwnMailVariables(context.Background(), w.pool, w.ws, w.svc); err != nil || len(own) != 0 {
		t.Fatalf("own = %v %v", own, err)
	}
	w.own(t, "SMTP_SERVER", false)
	if out := w.fill(t); len(out) != 0 {
		t.Fatalf("a typed SMTP_SERVER: filled %v", out)
	}
}

// Laravel sends from MAIL_FROM_ADDRESS, which is filled: its own EMAIL_FROM
// is not what it sends from (#1286 review).
func TestAppMailLaravelSenderLine(t *testing.T) {
	w := newAppWorld(t, "laravel")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.own(t, "EMAIL_FROM", false)
	m, err := notify.GetAppMail(context.Background(), w.pool, admin, w.ws, w.svc)
	if err != nil || strings.Contains(m.Line, "EMAIL_FROM") || !strings.Contains(m.Line, "noreply@telema.example") {
		t.Fatalf("line = %q %v", m.Line, err)
	}
}

// A part whose last deploy filled the workspace's mail and whose next fills
// none, because it now sets MAIL_SERVER: said before the deploy and after,
// naming MAIL_SERVER (#1286 review, point 2).
func TestMailStoppedNamesWhatBlocksIt(t *testing.T) {
	ctx := context.Background()
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 1, append(slices.Clone(nodeFilled), "DATABASE_URL"))
	w.own(t, "MAIL_SERVER", false)
	stop, err := notify.MailWarning(ctx, w.pool, w.service(t), resolved("DATABASE_URL"))
	if err != nil || stop == nil {
		t.Fatalf("before the deploy: %+v %v", stop, err)
	}
	if strings.Join(stop.Lost, ",") != strings.Join(nodeFilled, ",") || strings.Join(stop.Blockers, ",") != "MAIL_SERVER" || stop.Shared {
		t.Fatalf("stop = %+v", stop)
	}
	what, todo := stop.What("Telema"), stop.Todo()
	if !strings.Contains(what, "MAIL_SERVER") || !strings.Contains(todo, "MAIL_SERVER") || !strings.Contains(todo, "Use") {
		t.Fatalf("what %q todo %q", what, todo)
	}
	w.deployed(t, 2, []string{"DATABASE_URL"})
	after, state, err := notify.MailStopped(ctx, w.pool, w.ws, w.svc)
	if err != nil || after == nil || state != notify.MailBlocked || strings.Join(after.Lost, ",") != strings.Join(nodeFilled, ",") {
		t.Fatalf("after the deploy: %+v %v %v", after, state, err)
	}
	// Another deploy, still blocked: nothing new stopped, but still blocked,
	// so an open alert stays open.
	w.deployed(t, 3, []string{"DATABASE_URL"})
	if again, state, err := notify.MailStopped(ctx, w.pool, w.ws, w.svc); err != nil || again != nil || state != notify.MailBlocked {
		t.Fatalf("still blocked: %+v %v %v", again, state, err)
	}
	// Filled again at the next deploy: nothing to say.
	if _, err := w.pool.Exec(ctx, `delete from variables where name = 'MAIL_SERVER'`); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 4, nodeFilled)
	if again, state, err := notify.MailStopped(ctx, w.pool, w.ws, w.svc); err != nil || again != nil || state != notify.MailFilled {
		t.Fatalf("filled again: %+v %v %v", again, state, err)
	}
}

// A shared blocker cannot be removed by Use: the words say where it is.
func TestMailStoppedSharedBlocker(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 1, nodeFilled)
	w.own(t, "EMAIL_HOST", true)
	stop, err := notify.MailWarning(context.Background(), w.pool, w.service(t), resolved())
	if err != nil || stop == nil || !stop.Shared || !strings.Contains(stop.Todo(), "environment") {
		t.Fatalf("stop = %+v %v", stop, err)
	}
}

// Nothing is said when the switch is off, at a first deploy, when the last
// deploy filled none, or when nothing blocks.
func TestMailStoppedQuiet(t *testing.T) {
	ctx := context.Background()
	w := newAppWorld(t, "node")
	w.own(t, "MAIL_SERVER", false)
	w.deployed(t, 1, nodeFilled)
	if stop, err := notify.MailWarning(ctx, w.pool, w.service(t), resolved()); err != nil || stop != nil {
		t.Fatalf("switch off: %+v %v", stop, err)
	}
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	first := newAppWorld(t, "node")
	if err := first.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	first.own(t, "MAIL_SERVER", false)
	if stop, err := notify.MailWarning(ctx, first.pool, first.service(t), resolved()); err != nil || stop != nil {
		t.Fatalf("first deploy: %+v %v", stop, err)
	}
	none := newAppWorld(t, "node")
	if err := none.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	none.deployed(t, 1, []string{})
	none.own(t, "MAIL_SERVER", false)
	if stop, err := notify.MailWarning(ctx, none.pool, none.service(t), resolved()); err != nil || stop != nil {
		t.Fatalf("filled none before: %+v %v", stop, err)
	}
	free := newAppWorld(t, "node")
	if err := free.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	free.deployed(t, 1, nodeFilled)
	if stop, err := notify.MailWarning(ctx, free.pool, free.service(t), resolved(nodeFilled...)); err != nil || stop != nil {
		t.Fatalf("not blocked: %+v %v", stop, err)
	}
}

// A last deploy from before Stackstead recorded what it filled (1.6.0) is
// taken to have filled the framework's names when the switch was on then and
// only a name 1.6.0 did not block stops it now.
func TestMailStoppedFromBeforeTheRecord(t *testing.T) {
	ctx := context.Background()
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 1, nil)
	w.own(t, "MAIL_SERVER", false)
	stop, err := notify.MailWarning(ctx, w.pool, w.service(t), resolved())
	if err != nil || stop == nil || strings.Join(stop.Lost, ",") != "SMTP_FROM,SMTP_HOST,SMTP_PASS,SMTP_PORT,SMTP_USER" {
		t.Fatalf("stop = %+v %v", stop, err)
	}
	old := newAppWorld(t, "node")
	if err := old.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	old.deployed(t, 1, nil)
	old.own(t, "SMTP_HOST", false) // blocked in 1.6.0 too: nothing changes
	if stop, err := notify.MailWarning(ctx, old.pool, old.service(t), resolved()); err != nil || stop != nil {
		t.Fatalf("blocked before too: %+v %v", stop, err)
	}
}

// A mail variable removed but still live (Use stages its removal) does not
// stop the fill of the deploy that removes it: that deploy reads the staged
// set, where it is gone. A deploy of what runs now (a push) still reads it,
// and fills nothing; so does anything that does not say which it reads.
func TestAppMailRemovedAtThisDeploy(t *testing.T) {
	ctx := context.Background()
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, live, live_value_sealed)
		values ($1, $2, $3, $4, 'MAIL_SERVER', '{"version":1}', 'x')`, uuid.New(), w.ws, w.env, w.svc); err != nil {
		t.Fatal(err)
	}
	fill := func(ctx context.Context) int {
		out, err := notify.AppMailAutomatic(w.d.Box)(ctx, w.pool, w.service(t))
		if err != nil {
			t.Fatal(err)
		}
		return len(out)
	}
	if n := fill(variables.ForDeploy(ctx, variables.Next)); n != len(nodeFilled) {
		t.Fatalf("dashboard deploy filled %d", n)
	}
	if n := fill(variables.ForDeploy(ctx, variables.Live)); n != 0 {
		t.Fatalf("push deploy filled %d", n)
	}
	if n := fill(ctx); n != 0 {
		t.Fatalf("unsaid filled %d", n)
	}
}

// A shared mail variable staged for deletion is still what the other parts
// run: a part's first deploy (#1653) reads it as live, so it fills nothing,
// where a dashboard deploy, which carries the deletion out, fills it.
func TestAppMailSharedDeletionOnAFirstDeploy(t *testing.T) {
	ctx := context.Background()
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, live, live_value_sealed)
		values ($1, $2, $3, null, 'MAIL_SERVER', '{"version":1}', 'x')`, uuid.New(), w.ws, w.env); err != nil {
		t.Fatal(err)
	}
	fill := func(ctx context.Context) int {
		out, err := notify.AppMailAutomatic(w.d.Box)(ctx, w.pool, w.service(t))
		if err != nil {
			t.Fatal(err)
		}
		return len(out)
	}
	if n := fill(variables.ForDeploy(ctx, variables.FirstDeploy)); n != 0 {
		t.Fatalf("a first deploy filled %d with the shared MAIL_SERVER still live", n)
	}
	if n := fill(variables.ForDeploy(ctx, variables.Next)); n != len(nodeFilled) {
		t.Fatalf("a dashboard deploy filled %d", n)
	}
}

// 1.6.0 blocked on a copied example value too: a part with one filled
// nothing then, so nothing stopped now (#1286 review of this change).
func TestMailStoppedFromBeforeTheRecordWithExample(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 1, nil)
	w.ownExample(t, "SMTP_HOST", false)
	w.own(t, "EMAIL_HOST_USER", false)
	if stop, err := notify.MailWarning(context.Background(), w.pool, w.service(t), resolved()); err != nil || stop != nil {
		t.Fatalf("stop = %+v %v", stop, err)
	}
}

// A name left empty because an example copied it, or one the framework does
// not read, is never said to be lost.
func TestMailStoppedOnlyTheFrameworksNames(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 1, append([]string{"MAIL_HOST"}, nodeFilled...))
	w.own(t, "MAIL_SERVER", false)
	stop, err := notify.MailWarning(context.Background(), w.pool, w.service(t), resolved())
	if err != nil || stop == nil || slices.Contains(stop.Lost, "MAIL_HOST") {
		t.Fatalf("stop = %+v %v", stop, err)
	}
}

// openMailStopped opens a Mail stopped alert on the part.
func (w *appWorld) openMailStopped(t *testing.T) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo)
		values ($1, $2, 'mail-stopped', 'service', $3, 'web', 'action', now(), 'Mail stopped: web', 'w', 'm', 't')`, uuid.New(), w.ws, w.svc); err != nil {
		t.Fatal(err)
	}
}

func (w *appWorld) mailStoppedOpen(t *testing.T) bool {
	t.Helper()
	var open bool
	_ = w.pool.QueryRow(context.Background(), `select exists (select 1 from alerts where kind = 'mail-stopped' and subject_id = $1 and state = 'open')`, w.svc).Scan(&open)
	return open
}

// Turning the switch off closes Mail stopped at once, quietly: the mail was
// not filled again, so nothing says it was (#1292 review).
func TestMailSwitchOffClosesMailStopped(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.openMailStopped(t)
	if err := w.switchOn(t, false); err != nil {
		t.Fatal(err)
	}
	if w.mailStoppedOpen(t) {
		t.Fatal("still open with the switch off")
	}
	var words string
	_ = w.pool.QueryRow(context.Background(), `select summary from activity where action = 'alert.resolved' order by id desc limit 1`).Scan(&words)
	if !strings.Contains(words, "turned off") || strings.Contains(words, "filled again") {
		t.Fatalf("activity = %q", words)
	}
}

// After a deploy, what blocks is what runs now: a staged mail server is not
// named until it is deployed (#1292 review).
func TestMailStoppedNamesWhatRuns(t *testing.T) {
	ctx := context.Background()
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 1, nodeFilled)
	if _, err := w.pool.Exec(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed)
		values ($1, $2, $3, $4, 'MAIL_SERVER', '{"version":1}', 'x')`, uuid.New(), w.ws, w.env, w.svc); err != nil { // staged only
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, live, live_value_sealed, next, next_value_sealed)
		values ($1, $2, $3, $4, 'MAIL_HOST', '{"version":1}', 'x', '{"version":1}', 'x')`, uuid.New(), w.ws, w.env, w.svc); err != nil {
		t.Fatal(err)
	}
	w.deployed(t, 2, []string{})
	stop, state, err := notify.MailStopped(ctx, w.pool, w.ws, w.svc)
	if err != nil || stop == nil || state != notify.MailBlocked || strings.Join(stop.Blockers, ",") != "MAIL_HOST" {
		t.Fatalf("stop = %+v %v %v", stop, state, err)
	}
	if _, err := w.pool.Exec(ctx, `update services set use_workspace_mail = false where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	if _, state, _ := notify.MailStopped(ctx, w.pool, w.ws, w.svc); state != notify.MailOff {
		t.Fatalf("switch off: state %v", state)
	}
}
