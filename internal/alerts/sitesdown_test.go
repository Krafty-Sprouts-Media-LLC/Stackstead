package alerts_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// The server-down alert follows its most important app (owner,
// 2026-12-04): it wakes if any app on the server would, otherwise it takes
// the highest level among them.
func TestSitesDownFollowsItsMostImportantApp(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	level := func() notify.Level {
		return w.e.RouteOf(ctx, w.pool, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSitesDown, SubjectKind: "server",
			SubjectID: w.server, Severity: alerts.Outage}).Level
	}
	// No checked app on it: the kind and severity decide.
	if l := level(); l != notify.Wake {
		t.Fatalf("no apps: %s, want wake", l)
	}
	var env, proj uuid.UUID
	_ = w.pool.QueryRow(ctx, `select e.id, e.project_id from services s join environments e on e.id = s.environment_id where s.id = $1`, w.svc).Scan(&env, &proj)
	exec(`update projects set production_env_id = $2, matters_less = true where id = $1`, proj, env)
	exec(`insert into uptime_checks (id, workspace_id, service_id, address) values ($1, $2, $3, 'shop.example')`, uuid.New(), w.ws, w.svc)
	// Its only app matters less: tell today, not wake.
	if l := level(); l != notify.Today {
		t.Fatalf("only an app that matters less: %s, want today", l)
	}
	// A second app on it whose production would wake: it wakes.
	proj2, env2, svc2 := uuid.New(), uuid.New(), uuid.New()
	exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Blog')`, proj2, w.ws)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env2, w.ws, proj2, w.server)
	exec(`update projects set production_env_id = $2 where id = $1`, proj2, env2)
	exec(`insert into services (id, workspace_id, environment_id, kind, name, image, status) values ($1, $2, $3, 'app', 'blog-web', 'nginx', 'running')`, svc2, w.ws, env2)
	exec(`insert into uptime_checks (id, workspace_id, service_id, address) values ($1, $2, $3, 'blog.example')`, uuid.New(), w.ws, svc2)
	if l := level(); l != notify.Wake {
		t.Fatalf("one app that wakes: %s, want wake", l)
	}
	// Its Site down muted: that app wakes no one, so the server alert does not either.
	var blogCheck uuid.UUID
	_ = w.pool.QueryRow(ctx, `select id from uptime_checks where service_id = $1`, svc2).Scan(&blogCheck)
	exec(`insert into alert_mutes (workspace_id, kind, subject_id) values ($1, 'site-down', $2)`, w.ws, blogCheck)
	if l := level(); l != notify.Today {
		t.Fatalf("the app that would wake is muted: %s, want today", l)
	}
	// Every address muted: still told, today, never a wake.
	var shopCheck uuid.UUID
	_ = w.pool.QueryRow(ctx, `select id from uptime_checks where service_id = $1`, w.svc).Scan(&shopCheck)
	exec(`insert into alert_mutes (workspace_id, kind, subject_id) values ($1, 'site-down', $2)`, w.ws, shopCheck)
	if l := level(); l != notify.Today {
		t.Fatalf("every address muted: %s, want today", l)
	}
}

// A server whose apps run only non-production copies tells today.
func TestSitesDownOnlyNonProductionIsToday(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	var env, proj uuid.UUID
	_ = w.pool.QueryRow(ctx, `select e.id, e.project_id from services s join environments e on e.id = s.environment_id where s.id = $1`, w.svc).Scan(&env, &proj)
	other := uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`update environments set name = 'staging' where id = $1`, []any{env}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{other, w.ws, proj, w.server}},
		{`update projects set production_env_id = $2 where id = $1`, []any{proj, other}},
		{`insert into uptime_checks (id, workspace_id, service_id, address) values ($1, $2, $3, 'staging.shop.example')`, []any{uuid.New(), w.ws, w.svc}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	l := w.e.RouteOf(ctx, w.pool, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSitesDown, SubjectKind: "server",
		SubjectID: w.server, Severity: alerts.Outage}).Level
	if l != notify.Today {
		t.Fatalf("only a staging copy on it: %s, want today", l)
	}
}

// Sites down can be muted for one server, like any rule.
func TestSitesDownCanBeMuted(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	admin := actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}
	raw, _ := json.Marshal(map[string]any{"kind": alerts.KindSitesDown, "subjectId": w.server})
	if _, err := w.reg.Execute(ctx, "alert.mute", actions.Call{Actor: admin, WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	_ = w.e.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSitesDown, SubjectKind: "server", SubjectID: w.server, Name: "edge-01",
		Severity: alerts.Outage, Title: "x", What: "x"})
	if _, ok := alerts.OpenID(ctx, w.pool, &w.ws, alerts.KindSitesDown, w.server); ok {
		t.Fatal("a muted sites-down alert opened")
	}
}

// A one-off held under an alert the sweep ends is sent, not left held.
func TestSweepSendsAHeldOneOff(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	_ = w.r.E.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindSitesDown, SubjectKind: "server", SubjectID: w.server, Name: "edge-01",
		Severity: alerts.Outage, Title: "x", What: "x"})
	cause, _ := alerts.OpenID(ctx, w.pool, &w.ws, alerts.KindSitesDown, w.server)
	if err := w.r.E.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: alerts.KindDeployFailed, SubjectKind: "service", SubjectID: w.svc, Name: "shop-web",
		Severity: alerts.Action, Title: "Deploy failed: shop-web", What: "x",
		Cause: &alerts.Cause{Strength: alerts.Known, Text: "x", CausedBy: &cause}}); err != nil {
		t.Fatal(err)
	}
	var held bool
	_ = w.pool.QueryRow(ctx, `select held from alerts where kind = 'deploy-failed' and state = 'open'`).Scan(&held)
	if !held {
		t.Fatal("the deploy failure was not held under the server's alert")
	}
	if err := w.r.Tick(ctx); err != nil { // no checks on the server: the sweep ends sites-down
		t.Fatal(err)
	}
	var causedBy *uuid.UUID
	_ = w.pool.QueryRow(ctx, `select held, caused_by from alerts where kind = 'deploy-failed' and state = 'open'`).Scan(&held, &causedBy)
	if held || causedBy != nil {
		t.Fatalf("held %v caused_by %v after the sweep, want sent", held, causedBy)
	}
	var sent, again *time.Time
	_ = w.pool.QueryRow(ctx, `select last_sent_at from alerts where kind = 'deploy-failed' and state = 'open'`).Scan(&sent)
	if sent == nil {
		t.Fatal("the deploy failure was let go but never sent")
	}
	w.now = w.now.Add(time.Minute)
	if err := w.r.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	_ = w.pool.QueryRow(ctx, `select last_sent_at from alerts where kind = 'deploy-failed' and state = 'open'`).Scan(&again)
	if again == nil || !again.Equal(*sent) {
		t.Fatalf("a second sweep sent it again: %v then %v", sent, again)
	}
}
