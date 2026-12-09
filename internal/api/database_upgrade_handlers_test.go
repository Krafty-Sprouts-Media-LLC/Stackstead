// Tests for a database's major version through the control server: asking
// for one is for owners, answers at once and hands the try to the
// background; the latest try reads back.
package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
)

type fakeDBUpgrades struct {
	done    chan databases.RehearsalStart
	upgrade chan databases.UpgradeStart
	back    chan databases.GoBackStart
}

func (f *fakeDBUpgrades) RunRehearsal(_ context.Context, st databases.RehearsalStart) { f.done <- st }
func (f *fakeDBUpgrades) RunUpgrade(_ context.Context, st databases.UpgradeStart)     { f.upgrade <- st }
func (f *fakeDBUpgrades) RunGoBack(_ context.Context, st databases.GoBackStart)       { f.back <- st }

func TestDatabaseUpgradeThroughTheServer(t *testing.T) {
	up := &fakeDBUpgrades{done: make(chan databases.RehearsalStart, 1), upgrade: make(chan databases.UpgradeStart, 1), back: make(chan databases.GoBackStart, 1)}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.DBUpgrades = up })
	c, ws := e.admin()
	_, env, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "17"})
	db := d["id"].(string)

	if code, out := e.do(c, "GET", base+"/services/"+db+"/upgrade", nil); code != 200 || out["run"] != nil {
		t.Fatalf("no try yet = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/upgrade", map[string]any{"version": "18"}); code != 422 || !strings.Contains(toJSON(out), "has not started yet") {
		t.Fatalf("before it started = %d %v", code, out)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `update services set live_image = image, live_tag = tag, live_settings = settings where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "admin")
	if code, _ := e.do(dev, "POST", base+"/databases/"+db+"/upgrade/rehearse", map[string]any{"version": "18"}); code != 403 {
		t.Fatalf("an admin = %d", code)
	}
	code, out := e.do(c, "POST", base+"/databases/"+db+"/upgrade", map[string]any{"version": "18"})
	if code != 202 || out["to"] != "18" || out["from"] != "17" {
		t.Fatalf("upgrade = %d %v", code, out)
	}
	if st := <-up.done; st.To.Image != "postgres:18-trixie" || st.Name != "app-db" { // keeps its Debian release (#1494 item 7)
		t.Fatalf("handed over %+v", st)
	}
	code, out = e.do(c, "GET", base+"/services/"+db+"/upgrade", nil)
	run, _ := out["run"].(map[string]any)
	if code != 200 || run["state"] != "running" || run["to"] != "18" || run["kind"] != "rehearsal" {
		t.Fatalf("run = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/upgrade/rehearse", map[string]any{"version": "18"}); code != 422 || !strings.Contains(toJSON(out), "already being tried") {
		t.Fatalf("a second try at once = %d %v", code, out)
	}

	// Upgrade now opens only after a passed try.
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/upgrade/run", map[string]any{"version": "18"}); code != 422 {
		t.Fatalf("upgrade before a passed try = %d %v", code, out)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `update database_upgrade_runs set state = 'passed', ended_at = now(), took_ms = 60000 where database_id = $1`, db); err != nil {
		t.Fatal(err)
	}
	code, out = e.do(c, "POST", base+"/databases/"+db+"/upgrade/run", map[string]any{"version": "18"})
	if code != 202 || out["minutes"] != float64(2) {
		t.Fatalf("upgrade = %d %v", code, out)
	}
	st := <-up.upgrade
	if _, err := e.deps.Pool.Exec(context.Background(), `update database_upgrade_runs set state = 'passed', ended_at = now(), kept_until = now() + interval '7 days',
		detail = '{"oldVersion":"17","newVersion":"18"}' where id = $1`, st.RunID); err != nil {
		t.Fatal(err)
	}
	_, out = e.do(c, "GET", base+"/services/"+db+"/upgrade", nil)
	if run, _ := out["run"].(map[string]any); run["canGoBack"] != true || run["kind"] != "upgrade" {
		t.Fatalf("run = %v", out)
	}
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/upgrade/back", nil); code != 202 || out["to"] != "17" {
		t.Fatalf("go back = %d %v", code, out)
	}
	if gb := <-up.back; gb.Detail.OldVersion != "17" {
		t.Fatalf("handed over %+v", gb)
	}
}
