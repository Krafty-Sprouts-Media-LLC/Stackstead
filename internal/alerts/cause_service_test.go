// Tests for the cause of a crash, a stop or a failed run (design
// 2026-11-20-alert-cause, 7.3): the checks in order, the first that fits
// gives the cause, and "ran out of memory" only with Docker's flag.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

const gb = 1 << 30

// died records a death now, with Docker's out-of-memory flag.
func (w *rworld) died(t *testing.T, code int, oom bool) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `insert into service_deaths (service_id, server_id, at, exit_code, container, oom_killed)
		values ($1, $2, $3, $4, $5, $6)`, w.svc, w.server, w.now, code, uuid.NewString(), oom); err != nil {
		t.Fatal(err)
	}
}

// memory stores a sample of the service's memory at a time.
// memory stores a sample of one copy using used of its limit, and sets
// that limit on the running service.
func (w *rworld) memory(t *testing.T, at time.Time, used, limit int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, mem_bytes, mem_limit_bytes)
		values ($1, $2, $3, $4, $5)`, w.svc, w.server, at, used, limit); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update services set live_settings = live_settings || jsonb_build_object('memoryBytes', $2::bigint) where id = $1`, w.svc, limit); err != nil {
		t.Fatal(err)
	}
}

// Two copies of 1 GB are sampled as 2 GB of limit; the cause names one
// copy's limit. With no limit set there is none to be at.
func TestCauseNamesOneCopysLimit(t *testing.T) {
	w := newRWorld(t)
	w.memory(t, w.now.Add(-2*time.Minute), 2*gb-20<<20, 2*gb)
	_, _ = w.pool.Exec(context.Background(), `update services set live_settings = live_settings || '{"memoryBytes": 1073741824}' where id = $1`, w.svc)
	w.died(t, 137, false)
	if c := w.cause(t, alerts.KindCrashing, w.now); c.Strength != alerts.Likely || !strings.Contains(c.Text, "of its 1 GB limit") {
		t.Fatalf("cause %+v", c)
	}
	_, _ = w.pool.Exec(context.Background(), `update services set live_settings = live_settings - 'memoryBytes' where id = $1`, w.svc)
	if c := w.cause(t, alerts.KindCrashing, w.now); c.Short == "memory at its limit" {
		t.Fatalf("no limit set, yet %+v", c)
	}
}

func (w *rworld) cause(t *testing.T, kind string, began time.Time) *alerts.Cause {
	t.Helper()
	c := w.r.ServiceCause(context.Background(), w.ws, w.svc, w.server, kind, began, nil)
	if c == nil {
		t.Fatal("no cause")
	}
	return c
}

func facts(c *alerts.Cause) string {
	var s []string
	for _, f := range c.Facts {
		s = append(s, f.Text)
	}
	return strings.Join(s, " | ")
}

func TestCauseServerSilentFirst(t *testing.T) {
	w := newRWorld(t)
	_ = w.e.Raise(context.Background(), alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindServerSilent, SubjectKind: "server", SubjectID: w.server,
		Name: "edge-01", Severity: alerts.Outage, Title: "Not reporting: edge-01", What: "edge-01 has not reported."})
	w.died(t, 137, true)
	c := w.cause(t, alerts.KindStopped, w.now)
	if c.Strength != alerts.Known || c.CausedBy == nil || !strings.Contains(c.Text, "edge-01") {
		t.Fatalf("cause %+v", c)
	}
}

func TestCauseOOMFlagKnown(t *testing.T) {
	w := newRWorld(t)
	began := w.now
	w.deploy(t, began.Add(-14*time.Minute), "dashboard", "Adaeze", "8c41f0e", "Add image resizing")
	w.memory(t, began.Add(-30*time.Minute), 400<<20, gb)
	w.memory(t, began.Add(-time.Minute), gb, gb)
	w.died(t, 137, true)
	c := w.cause(t, alerts.KindCrashing, began)
	if c.Strength != alerts.Known || c.Text != "It ran out of memory. Docker stopped it at its 1 GB limit." || c.Short != "out of memory" {
		t.Fatalf("cause %+v", c)
	}
	if f := facts(c); !strings.Contains(f, "Stopped by Docker for memory") || !strings.Contains(f, "Add image resizing") || !strings.Contains(f, "400 MB") {
		t.Fatalf("facts %q", f)
	}
	if c.Action == nil || c.Action.Label != "Change its memory" || !strings.Contains(c.Action.Link, "/settings?") || !strings.Contains(c.Action.Link, "sec=parts") || !strings.Contains(c.Todo, "roll back") {
		t.Fatalf("action %+v todo %q", c.Action, c.Todo)
	}
}

func TestCauseKilledAtLimitLikely(t *testing.T) {
	w := newRWorld(t)
	w.memory(t, w.now.Add(-2*time.Minute), 990<<20, gb)
	w.died(t, 137, false)
	c := w.cause(t, alerts.KindCrashing, w.now)
	if c.Strength != alerts.Likely || c.Text != "It was killed (exit 137) with memory at 97% of its 1 GB limit." {
		t.Fatalf("cause %+v", c)
	}
}

func TestOldHelperDeathNeverSaysOutOfMemory(t *testing.T) {
	w := newRWorld(t)
	w.memory(t, w.now.Add(-2*time.Minute), 400<<20, gb)
	w.died(t, 137, false)
	c := w.cause(t, alerts.KindCrashing, w.now)
	if c.Strength != alerts.NoClear || strings.Contains(c.Text+facts(c), "out of memory") || !strings.Contains(facts(c), "it was killed") {
		t.Fatalf("cause %+v facts %q", c, facts(c))
	}
}

func TestCauseCommandNotFound(t *testing.T) {
	w := newRWorld(t)
	w.died(t, 127, false)
	c := w.cause(t, alerts.KindCrashing, w.now)
	if c.Strength != alerts.Known || c.Text != "The command that starts it was not found (exit 127)." {
		t.Fatalf("cause %+v", c)
	}
}

func TestCauseDatabaseDownLikely(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	db := uuid.New()
	var env uuid.UUID
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
	if _, err := w.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, settings, status)
		values ($1, $2, $3, 'database', 'shop-db', 'postgres', '{}', 'running')`, db, w.ws, env); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, db, w.svc); err != nil {
		t.Fatal(err)
	}
	_ = w.e.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindStopped, SubjectKind: "service", SubjectID: db, Name: "shop-db",
		Severity: alerts.Outage, Title: "Stopped: shop-db", What: "shop-db has no running copy."})
	w.died(t, 1, false)
	c := w.cause(t, alerts.KindCrashing, w.now)
	if c.Strength != alerts.Likely || c.CausedBy == nil || !strings.Contains(c.Text, "shop-db") {
		t.Fatalf("cause %+v", c)
	}
}

func TestCauseRecentDeployLikely(t *testing.T) {
	w := newRWorld(t)
	w.deploy(t, w.now.Add(-4*time.Minute), "dashboard", "Adaeze", "", "")
	w.died(t, 1, false)
	c := w.cause(t, alerts.KindCrashing, w.now)
	if c.Strength != alerts.Likely || !strings.HasPrefix(c.Text, "Began 4 minutes after Adaeze") || c.Short != "a recent deploy" ||
		c.Action == nil || c.Action.Label != "See that change" {
		t.Fatalf("cause %+v", c)
	}
}

func TestCauseNoneSaysWhatWasSeen(t *testing.T) {
	w := newRWorld(t)
	w.memory(t, w.now.Add(-2*time.Minute), 310<<20, gb)
	w.died(t, 1, false)
	c := w.cause(t, alerts.KindStopped, w.now)
	f := facts(c)
	if c.Strength != alerts.NoClear || !strings.Contains(f, "exit code 1 (the app stopped with an error)") ||
		!strings.Contains(f, "Nothing changed in the hour before") || !strings.Contains(f, "Memory was at 30% of its limit") {
		t.Fatalf("cause %+v facts %q", c, f)
	}
	if c.Action == nil || c.Action.Label != "See its last log lines" {
		t.Fatalf("action %+v", c.Action)
	}
}

func TestCrashingAlertCarriesCause(t *testing.T) {
	w := newRWorld(t)
	for range 3 {
		w.died(t, 137, true)
		w.tick(t, 2*time.Minute)
	}
	var strength, short string
	_ = w.pool.QueryRow(context.Background(), `select cause_strength, cause_short from alerts where kind = 'crashing' and state = 'open'`).Scan(&strength, &short)
	if strength != "known" || short != "out of memory" {
		t.Fatalf("crashing alert cause %q %q", strength, short)
	}
}

// A run's exit code came from its server, so a silence still open after the
// reconnect is not its cause.
func TestRunFailedNotBlamedOnOldSilence(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	_ = w.r.E.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindServerSilent, SubjectKind: "server", SubjectID: w.server, Name: "edge-01",
		Severity: alerts.Outage, Title: "Not reporting: edge-01", What: "x"})
	code := 1
	c := w.r.ServiceCause(ctx, w.ws, w.svc, w.server, alerts.KindRunFailed, w.now, &code)
	if c == nil || strings.Contains(c.Text, "stopped reporting") {
		t.Fatalf("cause %+v", c)
	}
}

// A site's alert waits under its server's Unreachable or Sites down alert
// (#298); Crashing and Stopped do not, since the server still runs them.
func TestSiteCauseHeldByServerOutage(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	for _, k := range []string{alerts.KindUnreachable, alerts.KindSitesDown} {
		_ = w.r.E.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: k, SubjectKind: "server", SubjectID: w.server, Name: "edge-01",
			Severity: alerts.Outage, Title: "x: edge-01", What: "x"})
		id, _ := alerts.OpenID(ctx, w.pool, &w.ws, k, w.server)
		c := w.r.SiteCause(ctx, w.ws, w.svc, w.server, alerts.KindErrors, w.now, "")
		if c == nil || c.Strength != alerts.Known || c.CausedBy == nil || *c.CausedBy != id || !strings.Contains(c.Text, "edge-01") {
			t.Fatalf("%s: cause %+v", k, c)
		}
		if err := w.r.E.Clear(ctx, &w.ws, k, w.server); err != nil {
			t.Fatal(err)
		}
	}
	if c := w.r.SiteCause(ctx, w.ws, w.svc, w.server, alerts.KindErrors, w.now, ""); c == nil || c.CausedBy != nil {
		t.Fatalf("after both ended: %+v", c)
	}
}

// A sites-down alert for a server left with fewer than two checked
// addresses is swept, so it cannot hold visitors-stopped for good.
func TestSitesDownSweptWithoutChecks(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	_ = w.r.E.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSitesDown, SubjectKind: "server", SubjectID: w.server, Name: "edge-01",
		Severity: alerts.Outage, Title: "x", What: "x"})
	if err := w.r.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := alerts.OpenID(ctx, w.pool, &w.ws, alerts.KindSitesDown, w.server); ok {
		t.Fatal("sites-down stays open for a server with no checks")
	}
}
