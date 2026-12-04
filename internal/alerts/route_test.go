// Tests for how loud an alert is: outages wake, actions wait for today,
// advisories are kept; data at risk always wakes; an app that matters less
// and a copy that is not production are quieter.
package alerts_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestLevelOf(t *testing.T) {
	cases := []struct {
		kind, severity       string
		isDatabase, quietApp bool
		want                 notify.Level
	}{
		{"site-down", "outage", false, false, notify.Wake},
		{"slow", "action", false, false, notify.Today},
		{"cert-expiring", "advisory", false, false, notify.Keep},
		{"site-down", "outage", false, true, notify.Today},
		{"backup-failing", "action", false, true, notify.Wake},
		{"disk-full", "outage", false, true, notify.Wake},
		{"stopped", "outage", true, true, notify.Wake},
		{"crashing", "outage", true, true, notify.Wake},
		{"stopped", "outage", false, true, notify.Today},
		{"deploy-failed", "action", false, false, notify.Today},
		{"backup-late", "advisory", false, false, notify.Wake},
		{"platform-backup", "action", false, false, notify.Wake},
		{"storage-full", "action", false, false, notify.Wake},
		{"restore-test-failed", "action", false, true, notify.Wake},
		{"restore-test-skipped", "advisory", false, false, notify.Keep},
		{"restore-test-none", "action", false, false, notify.Today},
	}
	for _, c := range cases {
		if got := alerts.LevelOf(c.kind, c.severity, c.isDatabase, c.quietApp); got != c.want {
			t.Errorf("LevelOf(%q, %q, %v, %v) = %q, want %q", c.kind, c.severity, c.isDatabase, c.quietApp, got, c.want)
		}
	}
}

// app is a project with a production and a staging copy, one service in each.
type app struct {
	project, prod, staging, prodSvc, stagingSvc, db uuid.UUID
}

func (w *world) app(t *testing.T) app {
	t.Helper()
	ctx := context.Background()
	a := app{project: uuid.New(), prod: uuid.New(), staging: uuid.New(), prodSvc: uuid.New(), stagingSvc: uuid.New(), db: uuid.New()}
	server := uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, []any{server, w.ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{a.project, w.ws}},
		// Staging is made first: production is the mark, not the oldest copy.
		{`insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'staging', $4, now() - interval '1 day')`, []any{a.staging, w.ws, a.project, server}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'Production', $4)`, []any{a.prod, w.ws, a.project, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'shop-web', 'nginx')`, []any{a.prodSvc, w.ws, a.prod}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'shop-web', 'nginx')`, []any{a.stagingSvc, w.ws, a.staging}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'database', 'shop-db', 'postgres')`, []any{a.db, w.ws, a.staging}},
		// Production is the stored mark (#1306): the first copy made took
		// it, so the owner's choice is set here, as it is by an owner.
		{`update projects set production_env_id = $2 where id = $1`, []any{a.project, a.prod}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func (w *world) levelOf(t *testing.T, kind, severity string, svc uuid.UUID) notify.Route {
	t.Helper()
	a := alerts.Alert{WorkspaceID: &w.ws, Kind: kind, SubjectKind: "service", SubjectID: svc, Severity: severity}
	return w.e.RouteOf(context.Background(), w.pool, a)
}

func TestRouteQuietsNonProduction(t *testing.T) {
	w := newWorld(t)
	a := w.app(t)
	if r := w.levelOf(t, alerts.KindStopped, alerts.Outage, a.stagingSvc); r.Level != notify.Today || r.ProjectID == nil || *r.ProjectID != a.project {
		t.Fatalf("staging stopped: %+v, want today for the project", r)
	}
	if r := w.levelOf(t, alerts.KindStopped, alerts.Outage, a.prodSvc); r.Level != notify.Wake {
		t.Fatalf("production stopped: %q, want wake", r.Level)
	}
	// A database in a quiet copy is data at risk: it still wakes.
	if r := w.levelOf(t, alerts.KindStopped, alerts.Outage, a.db); r.Level != notify.Wake {
		t.Fatalf("staging database stopped: %q, want wake", r.Level)
	}
	if _, err := w.pool.Exec(context.Background(), `update environments set loud = true where id = $1`, a.staging); err != nil {
		t.Fatal(err)
	}
	if r := w.levelOf(t, alerts.KindStopped, alerts.Outage, a.stagingSvc); r.Level != notify.Wake {
		t.Fatalf("loud staging stopped: %q, want wake", r.Level)
	}
	// Moving the production mark to staging quiets the old production.
	if _, err := w.pool.Exec(context.Background(), `update projects set production_env_id = $1 where id = $2`, a.staging, a.project); err != nil {
		t.Fatal(err)
	}
	if r := w.levelOf(t, alerts.KindStopped, alerts.Outage, a.prodSvc); r.Level != notify.Today {
		t.Fatalf("old production stopped after the mark moved: %q, want today", r.Level)
	}
}

func TestRouteMattersLess(t *testing.T) {
	w := newWorld(t)
	a := w.app(t)
	if _, err := w.pool.Exec(context.Background(), `update projects set matters_less = true where id = $1`, a.project); err != nil {
		t.Fatal(err)
	}
	if r := w.levelOf(t, alerts.KindStopped, alerts.Outage, a.prodSvc); r.Level != notify.Today {
		t.Fatalf("stopped in an app that matters less: %q, want today", r.Level)
	}
	if r := w.levelOf(t, alerts.KindBackupFailing, alerts.Action, a.prodSvc); r.Level != notify.Wake {
		t.Fatalf("backup failing in an app that matters less: %q, want wake", r.Level)
	}
}

func TestRouteForServerAlert(t *testing.T) {
	w := newWorld(t)
	a := alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindServerSilent, SubjectKind: "server", SubjectID: uuid.New(), Severity: alerts.Outage}
	if r := w.e.RouteOf(context.Background(), w.pool, a); r.Level != notify.Wake || r.ProjectID != nil {
		t.Fatalf("server silent: %+v, want wake and no app", r)
	}
}

func TestOutboxKeepsTheLevel(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	a := w.app(t)
	if err := w.e.Raise(ctx, w.alert(a.stagingSvc, "shop-web")); err != nil {
		t.Fatal(err)
	}
	if err := w.e.Raise(ctx, w.alert(a.prodSvc, "shop-web")); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(time.Minute)
	if err := w.e.Clear(ctx, &w.ws, alerts.KindStopped, a.prodSvc); err != nil {
		t.Fatal(err)
	}
	rows, err := w.pool.Query(ctx, `select role, level from notification_outbox order by created_at`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var role, level string
		_ = rows.Scan(&role, &level)
		got = append(got, role+":"+level)
	}
	rows.Close()
	want := []string{"opened:today", "opened:wake", "resolved:wake"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("outbox levels %v, want %v", got, want)
	}
}

func TestDeployStarterHears(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	a := w.app(t)
	dev := uuid.New()
	if _, err := w.pool.Exec(ctx, `insert into users (id, email, password_hash) values ($1, 'dev@example.com', 'x')`, dev); err != nil {
		t.Fatal(err)
	}
	for _, by := range []*uuid.UUID{&dev, nil} {
		if _, err := w.pool.Exec(ctx, `delete from deployments`); err != nil {
			t.Fatal(err)
		}
		if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, started_by_user)
			values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'failed', $5)`, uuid.New(), w.ws, a.prod, a.prodSvc, by); err != nil {
			t.Fatal(err)
		}
		r := w.levelOf(t, alerts.KindDeployFailed, alerts.Action, a.prodSvc)
		if by != nil && (len(r.Mine) != 1 || r.Mine[0] != dev) || by == nil && len(r.Mine) != 0 {
			t.Fatalf("started by %v: mine = %v", by, r.Mine)
		}
	}
	// Another kind of alert is not the deploy starter's.
	if r := w.levelOf(t, alerts.KindStopped, alerts.Outage, a.prodSvc); len(r.Mine) != 0 {
		t.Fatalf("stopped: mine = %v, want nobody", r.Mine)
	}
}

func TestAppPeopleHear(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	a := w.app(t)
	viewer := uuid.New()
	if _, err := w.pool.Exec(ctx, `insert into users (id, email, password_hash) values ($1, 'viewer@example.com', 'x')`, viewer); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into project_people (project_id, user_id) values ($1, $2)`, a.project, viewer); err != nil {
		t.Fatal(err)
	}
	if r := w.levelOf(t, alerts.KindSlow, alerts.Action, a.prodSvc); r.Level != notify.Today || len(r.Mine) != 1 || r.Mine[0] != viewer {
		t.Fatalf("slow: %+v, want today and the viewer's", r)
	}
}
