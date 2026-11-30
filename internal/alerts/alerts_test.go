// Tests for how an alert lives: it opens once, is reminded at most daily,
// resolves saying how long it lasted, sends nothing when it ends before its
// message went out, and can be snoozed or muted. Also the outbox lease.
package alerts_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// recorder keeps what it was asked to send; gate, when set, holds each send.
type recorder struct {
	mu   sync.Mutex
	sent []notify.Message
	err  error
	gate chan struct{}
}

func (r *recorder) Send(_ context.Context, _ notify.Channel, _ string, m notify.Message) error {
	if r.gate != nil {
		<-r.gate
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.sent = append(r.sent, m)
	return nil
}

func (r *recorder) subjects() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, m := range r.sent {
		out = append(out, m.Subject)
	}
	return out
}

type world struct {
	pool *pgxpool.Pool
	ws   uuid.UUID
	rec  *recorder
	now  time.Time
	d    *notify.Deps
	e    *alerts.Engine
	reg  *actions.Registry
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &world{pool: pool, ws: ws.ID, rec: &recorder{}, now: time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return w.now }
	w.d = &notify.Deps{Pool: pool, Senders: map[string]notify.Sender{"telegram": w.rec, "email": w.rec}, Now: clock, Logf: t.Logf, PublicURL: "https://control.example.com"}
	w.e = &alerts.Engine{Pool: pool, Notify: w.d, Now: clock, Logf: t.Logf}
	w.reg = actions.NewRegistry(pool)
	alerts.RegisterActions(w.reg, w.e)
	w.channel(t, &w.ws)
	return w
}

// channel adds a channel that is on, for the workspace or (nil) the installation.
func (w *world) channel(t *testing.T, ws *uuid.UUID) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `insert into notification_channels (id, workspace_id, kind, name, config, is_on) values ($1, $2, 'telegram', 'Ops', '{}', true)`,
		uuid.New(), ws); err != nil {
		t.Fatal(err)
	}
}

func (w *world) alert(svc uuid.UUID, name string) alerts.Alert {
	return alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindStopped, SubjectKind: "service", SubjectID: svc, Name: name, Severity: alerts.Outage,
		Title: "Stopped: " + name, What: name + " has no running copy.", Matters: "Its site is down.", Todo: "Open its logs.", Link: "/w/x/services/" + svc.String()}
}

func (w *world) deliver(t *testing.T) {
	t.Helper()
	if err := w.d.Deliver(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (w *world) openAlerts(t *testing.T) int {
	t.Helper()
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from alerts where state = 'open'`).Scan(&n)
	return n
}

func TestRaiseOpensOnce(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	for range 3 {
		if err := w.e.Raise(ctx, w.alert(svc, "shop-web")); err != nil {
			t.Fatal(err)
		}
		w.now = w.now.Add(time.Minute)
	}
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Stopped: shop-web" || w.openAlerts(t) != 1 {
		t.Fatalf("sent %v, open %d; want one message and one alert", got, w.openAlerts(t))
	}
	if !strings.HasPrefix(w.rec.sent[0].Link, "https://control.example.com/w/") {
		t.Fatalf("link = %q, want the dashboard address in front", w.rec.sent[0].Link)
	}
}

func TestReminderAtMostDaily(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	w.now = w.now.Add(23 * time.Hour)
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	w.now = w.now.Add(time.Hour)
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 2 {
		t.Fatalf("sent %v, want the opening and one reminder a day later", got)
	}
}

func TestClearSaysHowLong(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	w.deliver(t)
	w.now = w.now.Add(12 * time.Minute)
	if err := w.e.Clear(ctx, &w.ws, alerts.KindStopped, svc); err != nil {
		t.Fatal(err)
	}
	_ = w.e.Clear(ctx, &w.ws, alerts.KindStopped, svc)
	w.deliver(t)
	if len(w.rec.sent) != 2 || !strings.Contains(w.rec.sent[1].What, "back after 12 minutes") {
		t.Fatalf("sent %+v, want a recovery saying back after 12 minutes", w.rec.sent)
	}
	if w.openAlerts(t) != 0 {
		t.Fatal("the alert is still open")
	}
}

func TestResolvedBeforeSentSendsNothing(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	w.now = w.now.Add(time.Minute)
	_ = w.e.Clear(ctx, &w.ws, alerts.KindStopped, svc)
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 0 {
		t.Fatalf("sent %v for a problem that ended before its message went out", got)
	}
}

func TestSnoozeStopsMessagesNotTheAlert(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	w.deliver(t)
	var id uuid.UUID
	_ = w.pool.QueryRow(ctx, `select id from alerts`).Scan(&id)
	dev := actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}
	raw, _ := json.Marshal(map[string]any{"id": id, "until": "resolved"})
	if _, err := w.reg.Execute(ctx, "alert.snooze", actions.Call{Actor: dev, WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(25 * time.Hour)
	_ = w.e.Raise(ctx, w.alert(svc, "shop-web"))
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || w.openAlerts(t) != 1 {
		t.Fatalf("sent %v, open %d; want no reminder while snoozed, the alert still open", got, w.openAlerts(t))
	}
	viewer := actions.Actor{Kind: actions.ActorPerson, Label: "v@example.com", Role: tenancy.RoleViewer}
	if _, err := w.reg.Execute(ctx, "alert.snooze", actions.Call{Actor: viewer, WorkspaceID: w.ws, Input: raw}); err == nil {
		t.Fatal("a viewer snoozed an alert")
	}
}

func TestMuteStopsTheRuleForOneService(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	quiet, loud := uuid.New(), uuid.New()
	admin := actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}
	raw, _ := json.Marshal(map[string]any{"kind": alerts.KindStopped, "subjectId": quiet})
	if _, err := w.reg.Execute(ctx, "alert.mute", actions.Call{Actor: admin, WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	_ = w.e.Raise(ctx, w.alert(quiet, "quiet-web"))
	_ = w.e.Raise(ctx, w.alert(loud, "loud-web"))
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Stopped: loud-web" || w.openAlerts(t) != 1 {
		t.Fatalf("sent %v, open %d", got, w.openAlerts(t))
	}
	dev := actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}
	if _, err := w.reg.Execute(ctx, "alert.unmute", actions.Call{Actor: dev, WorkspaceID: w.ws, Input: raw}); err == nil {
		t.Fatal("a developer turned a rule back on")
	}
	if _, err := w.reg.Execute(ctx, "alert.unmute", actions.Call{Actor: admin, WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	_ = w.e.Raise(ctx, w.alert(quiet, "quiet-web"))
	if w.openAlerts(t) != 2 {
		t.Fatal("the rule did not come back on")
	}
}

func TestLeasePreventsDoubleSend(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_ = w.e.Raise(ctx, w.alert(uuid.New(), "shop-web"))
	w.rec.gate = make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { _ = w.d.Deliver(ctx) })
	}
	time.Sleep(300 * time.Millisecond) // both deliveries have picked their rows
	close(w.rec.gate)
	wg.Wait()
	if got := w.rec.subjects(); len(got) != 1 {
		t.Fatalf("sent %v, want the message once", got)
	}
}

func TestDeliverRetriesKept(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_ = w.e.Raise(ctx, w.alert(uuid.New(), "shop-web"))
	w.rec.err = errors.New("connection refused")
	w.deliver(t)
	w.rec.err = nil
	w.deliver(t) // too soon: waits a minute after a failure
	if len(w.rec.sent) != 0 {
		t.Fatal("retried at once")
	}
	w.now = w.now.Add(2 * time.Minute)
	w.deliver(t)
	if len(w.rec.sent) != 1 {
		t.Fatalf("sent %d after the wait, want 1", len(w.rec.sent))
	}
}

func TestInstallationAlertsGoToInstallationChannels(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.channel(t, nil)
	a := w.alert(uuid.Nil, "Stackstead itself")
	a.WorkspaceID, a.Kind = nil, alerts.KindPlatformBackup
	if err := w.e.Raise(ctx, a); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from notification_outbox o join notification_channels c on c.id = o.channel_id where c.workspace_id is null`).Scan(&n)
	if n != 1 {
		t.Fatalf("installation outbox rows = %d, want 1", n)
	}
}

// A problem carried over from Phase 4 (an open alert with no message in the
// outbox, as the migration makes them) still says when it is fixed.
func TestCarriedOverAlertStillSaysRecovery(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	svc := uuid.New()
	if _, err := w.pool.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, last_sent_at, title, what, matters, todo)
		values ($1, $2, 'backup-failing', 'service', $3, 'shop-web', 'action', $4, $4, 'Backup failing: shop-web', 'w', 'm', 't')`,
		uuid.New(), w.ws, svc, w.now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	(&alerts.Backups{E: w.e}).Recovered(ctx, w.ws, svc, "shop-web")
	w.deliver(t)
	if got := w.rec.subjects(); len(got) != 1 || got[0] != "Backups working again: shop-web" {
		t.Fatalf("sent %v, want the recovery", got)
	}
}

// The assistant's cap alert is raised once while open and ended when the
// cap is cleared (Phase 7 assistant, task 4).
func TestAssistantCapAlertOnceAndCleared(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	a := &alerts.Assistant{E: w.e}
	ws, _ := uuid.Parse(w.ws.String())
	a.CapReached(ctx, ws, 2000)
	a.CapReached(ctx, ws, 2000)
	var open int
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = $1 and resolved_at is null`, alerts.KindAssistantCap).Scan(&open)
	if open != 1 {
		t.Fatalf("open cap alerts = %d, want 1", open)
	}
	a.CapCleared(ctx, ws)
	_ = w.pool.QueryRow(ctx, `select count(*) from alerts where kind = $1 and resolved_at is null`, alerts.KindAssistantCap).Scan(&open)
	if open != 0 {
		t.Fatalf("still open after clearing: %d", open)
	}
}

func TestWakeRemindsAfterAnHour(t *testing.T) {
	ctx := context.Background()
	reminders := func(w *world) int {
		var n int
		_ = w.pool.QueryRow(ctx, `select count(*) from notification_outbox where role = 'reminder'`).Scan(&n)
		return n
	}
	raiseAt := func(t *testing.T, w *world, a alerts.Alert, start time.Time, after time.Duration) {
		t.Helper()
		w.now = start.Add(after)
		if err := w.e.Raise(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	// A wake alert (stopped, an outage): an hour, then a day after that.
	w := newWorld(t)
	start := w.now
	wake := w.alert(uuid.New(), "shop-web")
	for _, step := range []struct {
		after time.Duration
		want  int
	}{{0, 0}, {59 * time.Minute, 0}, {61 * time.Minute, 1}, {2 * time.Hour, 1}, {25 * time.Hour, 1}, {25*time.Hour + 2*time.Minute, 2}} {
		raiseAt(t, w, wake, start, step.after)
		if got := reminders(w); got != step.want {
			t.Fatalf("wake at +%v: %d reminders, want %d", step.after, got, step.want)
		}
	}
	// A today alert (slow, an action): only after a day.
	w = newWorld(t)
	start = w.now
	today := w.alert(uuid.New(), "shop-web")
	today.Kind, today.Severity = alerts.KindSlow, alerts.Action
	for _, step := range []struct {
		after time.Duration
		want  int
	}{{0, 0}, {61 * time.Minute, 0}, {24 * time.Hour, 1}} {
		raiseAt(t, w, today, start, step.after)
		if got := reminders(w); got != step.want {
			t.Fatalf("today at +%v: %d reminders, want %d", step.after, got, step.want)
		}
	}
	// A snoozed wake alert says nothing.
	w = newWorld(t)
	start = w.now
	snoozed := w.alert(uuid.New(), "shop-web")
	raiseAt(t, w, snoozed, start, 0)
	if _, err := w.pool.Exec(ctx, `update alerts set snoozed_till_resolved = true`); err != nil {
		t.Fatal(err)
	}
	raiseAt(t, w, snoozed, start, 61*time.Minute)
	if got := reminders(w); got != 0 {
		t.Fatalf("snoozed: %d reminders, want none", got)
	}
}

// The cap alert's recovery says what ended it, not the generic "its charts
// and logs show what happened".
func TestAssistantCapRecoveryText(t *testing.T) {
	title, what, matters, todo := alerts.Recovery(alerts.KindAssistantCap, "the assistant", 3*time.Hour)
	all := title + what + matters + todo
	if strings.Contains(all, "charts and logs") || !strings.Contains(all, "assistant") {
		t.Fatalf("recovery = %q %q %q %q", title, what, matters, todo)
	}
}
