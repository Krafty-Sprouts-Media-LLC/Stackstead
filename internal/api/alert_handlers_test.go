// Tests for the alerts, uptime and check-ins API: each person sees the
// alerts of the projects they see (and every server alert), developers
// snooze, admins mute, and admins alone see a check-in's URL.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func newAlertEnv(t *testing.T) *env {
	t.Helper()
	return newServerEnvChange(t, nil, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, PublicURL: "https://control.example.com"}
		d.Alerts = &alerts.Engine{Pool: d.Pool, Notify: d.Notify}
	})
}

// raise opens an alert of kind about a subject in the workspace.
func (e *env) raise(t *testing.T, ws, kind, subjectKind, subject, name string) {
	t.Helper()
	w, s := uuid.MustParse(ws), uuid.MustParse(subject)
	if err := e.deps.Alerts.Raise(context.Background(), alerts.Alert{WorkspaceID: &w, Kind: kind, SubjectKind: subjectKind, SubjectID: s, Name: name,
		Severity: alerts.Outage, Title: "Stopped: " + name, What: name + " stopped.", Matters: "It is down.", Todo: "Open its logs.", Link: "/w/" + ws}); err != nil {
		t.Fatal(err)
	}
}

func alertNames(out map[string]any) []string {
	var names []string
	list, _ := out["alerts"].([]any)
	for _, a := range list {
		names = append(names, a.(map[string]any)["name"].(string))
	}
	return names
}

func TestAlertsHideOtherProjects(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("set projects = %d %v", code, out)
	}
	var server string
	_ = e.deps.Pool.QueryRow(context.Background(), `select id::text from servers where workspace_id = $1`, ws).Scan(&server)
	e.raise(t, ws, alerts.KindStopped, "service", svc, "web")
	e.raise(t, ws, alerts.KindServerSilent, "server", server, "main-01")
	_, out := e.do(c, "GET", base+"/alerts?state=open", nil)
	if got := alertNames(out); len(got) != 2 {
		t.Fatalf("admin sees %v, want both", got)
	}
	_, out = e.do(dev, "GET", base+"/alerts?state=open", nil)
	if got := alertNames(out); len(got) != 1 || got[0] != "main-01" {
		t.Fatalf("developer on another project sees %v, want only the server alert", got)
	}
	_, n := e.do(dev, "GET", base+"/alerts/count", nil)
	if n["open"] != 1.0 {
		t.Fatalf("developer's count = %v", n)
	}
	a := out["alerts"].([]any)[0].(map[string]any)
	if a["what"] == "" || a["matters"] == "" || a["todo"] == "" || !strings.HasPrefix(a["link"].(string), "/") || strings.HasPrefix(a["link"].(string), "/w/") {
		t.Fatalf("alert = %v", a)
	}
}

func TestSnoozeNeedsDeveloper(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	e.raise(t, ws, alerts.KindStopped, "service", svc, "web")
	base := "/api/v1/workspaces/" + ws
	_, out := e.do(c, "GET", base+"/alerts", nil)
	id := out["alerts"].([]any)[0].(map[string]any)["id"].(string)
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "POST", base+"/alerts/"+id+"/snooze", map[string]any{"until": "1h"}); code != 403 {
		t.Fatalf("viewer snooze = %d, want 403", code)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(dev, "POST", base+"/alerts/"+id+"/snooze", map[string]any{"until": "1d"}); code != 200 {
		t.Fatalf("developer snooze = %d %v", code, out)
	}
	_, out = e.do(c, "GET", base+"/alerts", nil)
	if a := out["alerts"].([]any)[0].(map[string]any); a["snoozedUntil"] == nil {
		t.Fatalf("snoozed alert = %v", a)
	}
}

func TestMuteNeedsAdmin(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	body := map[string]any{"kind": alerts.KindStopped, "subjectId": svc}
	if code, _ := e.do(dev, "POST", base+"/alerts/mute", body); code != 403 {
		t.Fatalf("developer mute = %d, want 403", code)
	}
	if code, out := e.do(c, "POST", base+"/alerts/mute", body); code != 200 {
		t.Fatalf("admin mute = %d %v", code, out)
	}
	e.raise(t, ws, alerts.KindStopped, "service", svc, "web")
	if _, out := e.do(c, "GET", base+"/alerts", nil); len(alertNames(out)) != 0 {
		t.Fatalf("a muted rule raised %v", alertNames(out))
	}
	if code, out := e.do(c, "DELETE", base+"/alerts/mute", body); code != 200 {
		t.Fatalf("unmute = %d %v", code, out)
	}
}

func TestUptimeList(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	id := uuid.New()
	_, _ = e.deps.Pool.Exec(ctx, `insert into uptime_checks (id, workspace_id, service_id, address) values ($1, $2, $3, 'shop.example.com')`, id, ws, svc)
	_, _ = e.deps.Pool.Exec(ctx, `insert into uptime_results (check_id, at, up, status, ms) values ($1, $2, true, 200, 120)`, id, time.Now())
	_, _ = e.deps.Pool.Exec(ctx, `insert into uptime_days (check_id, day, up_share, slowest_ms) values ($1, current_date - 1, 0.99, 800)`, id)
	base := "/api/v1/workspaces/" + ws
	code, out := e.do(c, "GET", base+"/uptime", nil)
	list, _ := out["checks"].([]any)
	if code != 200 || len(list) != 1 {
		t.Fatalf("uptime = %d %v", code, out)
	}
	chk := list[0].(map[string]any)
	if chk["address"] != "shop.example.com" || chk["state"] != "up" || chk["serviceName"] != "web" || len(chk["days"].([]any)) != 1 {
		t.Fatalf("check = %v", chk)
	}
	code, one := e.do(c, "GET", base+"/uptime/"+id.String(), nil)
	if code != 200 || len(one["results"].([]any)) != 1 || one["incidents"] == nil {
		t.Fatalf("check page = %d %v", code, one)
	}
	if code, out := e.do(c, "PUT", base+"/uptime/"+id.String(), map[string]any{"path": "/health", "word": "ok"}); code != 200 {
		t.Fatalf("set path = %d %v", code, out)
	}
}

func TestCheckinURLForAdminsOnly(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	base := "/api/v1/workspaces/" + ws
	code, out := e.do(c, "POST", base+"/checkins", map[string]any{"name": "nightly import", "everyMinutes": 60})
	if code != 200 || !strings.Contains(out["url"].(string), "/c/") {
		t.Fatalf("make check-in = %d %v", code, out)
	}
	url := out["url"].(string)
	_, list := e.do(c, "GET", base+"/checkins", nil)
	if ci := list["checkins"].([]any)[0].(map[string]any); ci["url"] != url || ci["state"] != "waiting" {
		t.Fatalf("admin's list = %v", ci)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	raw := e.raw(dev, base+"/checkins")
	if strings.Contains(raw, "/c/") || !strings.Contains(raw, "nightly import") {
		t.Fatalf("developer's list = %s", raw)
	}
}

func TestAlertCountSaysWhenChecksArePaused(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, PublicURL: "https://control.example.com"}
		d.Alerts = &alerts.Engine{Pool: d.Pool, Notify: d.Notify}
		d.Gate = &alerts.Gate{Pool: d.Pool, Probe: func(context.Context) bool { return false }}
		d.Gate.Tick(context.Background())
	})
	c, ws := e.admin()
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/alerts/count", nil)
	if code != 200 || out["paused"] != true || out["cutOff"] != true {
		t.Fatalf("count = %d %v, want paused and cut off", code, out)
	}
}

func TestAlertAPIReturnsCause(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	e.raise(t, ws, alerts.KindCrashing, "service", svc, "web")
	if _, err := e.deps.Pool.Exec(context.Background(), `update alerts set cause_strength = 'known', cause_text = 'It ran out of memory.',
		cause_short = 'out of memory', cause_facts = '[{"at":"2026-11-20T17:52:00Z","text":"Stopped by Docker for memory (exit 137)"}]',
		cause_action = '{"label":"Change its memory","link":"/w/x/services/s/resources"}' where subject_id = $1`, svc); err != nil {
		t.Fatal(err)
	}
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/alerts?state=open", nil)
	a := out["alerts"].([]any)[0].(map[string]any)
	cause, _ := a["cause"].(map[string]any)
	facts, _ := cause["facts"].([]any)
	action, _ := cause["action"].(map[string]any)
	if cause["strength"] != "known" || cause["short"] != "out of memory" || len(facts) != 1 || action["label"] != "Change its memory" {
		t.Fatalf("cause = %v", a["cause"])
	}
}

// An open alert whose cause is memory carries its fix (#850): the sizes the
// server has room for, worked out when the list is read; the same alert
// without a cause that has a fix carries none.
func TestAlertAPIReturnsItsFix(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	e.raise(t, ws, alerts.KindCrashing, "service", svc, "web")
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `update alerts set cause_strength = 'known', cause_text = 'It ran out of memory.', cause_short = 'out of memory' where subject_id = $1`, svc); err != nil {
		t.Fatal(err)
	}
	fix := func() map[string]any {
		_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/alerts?state=open", nil)
		f, _ := out["alerts"].([]any)[0].(map[string]any)["fix"].(map[string]any)
		return f
	}
	// No memory limit set: the server's memory ran out, there is no setting to raise.
	if f := fix(); f != nil {
		t.Fatalf("no limit, yet a fix %v", f)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update services set live_settings = coalesce(live_settings, '{}'::jsonb) || '{"memoryBytes": 536870912}' where id = $1`, svc); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update servers set mem_total_bytes = 4294967296 where id = (select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1)`, svc); err != nil {
		t.Fatal(err)
	}
	f := fix()
	sizes, _ := f["sizes"].([]any)
	if f == nil || f["kind"] != "memory" || f["currentMb"] != float64(512) || len(sizes) != 4 {
		t.Fatalf("fix = %v", f)
	}
}

// #1798: an open Disk filling alert carries how many days are left, as stored when it was raised, so the header says "Disk full in about 2 days" without reading the alert's words.
func TestAlertAPIReturnsDiskFullInDays(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	id := e.addServer(t, ws, "edge-01", nil)
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `update servers set disk_total_bytes = 100e9 where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().Truncate(24 * time.Hour)
	for i := range 8 {
		if _, err := e.deps.Pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
			values (3600, 'server', $1, 'disk', $2, $3, $3, $3)`, id.String(), day.Add(time.Duration(i-7)*24*time.Hour), float64(10e9+i*10e9)); err != nil {
			t.Fatal(err)
		}
	}
	if err := metrics.Insert(ctx, e.deps.Pool, id, proto.Metrics{At: time.Now(), DiskUsedBytes: 50e9}); err != nil {
		t.Fatal(err)
	}
	w := uuid.MustParse(ws)
	if err := e.deps.Alerts.Raise(ctx, alerts.Alert{WorkspaceID: &w, Kind: alerts.KindDiskFilling, SubjectKind: "server", SubjectID: id, Name: "edge-01",
		Severity: alerts.Action, Title: "Disk filling: edge-01", What: "x", Matters: "m", Todo: "t", Link: "/w/" + ws, FullInDays: 5}); err != nil {
		t.Fatal(err)
	}
	e.raise(t, ws, alerts.KindServerSilent, "server", id.String(), "edge-01")
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/alerts?state=open", nil)
	var seen int
	for _, a := range out["alerts"].([]any) {
		a := a.(map[string]any)
		days, has := a["fullInDays"].(float64)
		if a["kind"] == alerts.KindDiskFilling {
			seen++
			if !has || days < 4.99 || days > 5.01 {
				t.Fatalf("disk alert fullInDays = %v", a["fullInDays"])
			}
		} else if has {
			t.Fatalf("%v carries fullInDays", a["kind"])
		}
	}
	if seen != 1 {
		t.Fatalf("saw %d disk alerts", seen)
	}
}

// An alert's level on the list is the one its route gives, not its
// severity's: Backup failing is an action but data at risk wakes, and an
// outage of an app that matters less is Tell me today (#1828).
func TestAlertListCarriesRouteLevel(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	w, s := uuid.MustParse(ws), uuid.MustParse(svc)
	if err := e.deps.Alerts.Raise(context.Background(), alerts.Alert{WorkspaceID: &w, Kind: alerts.KindBackupFailing, SubjectKind: "service", SubjectID: s, Name: "web",
		Severity: alerts.Action, Title: "Backup failing: web", What: "web's backup failed.", Matters: "Data is at risk.", Todo: "Open it.", Link: "/w/" + ws}); err != nil {
		t.Fatal(err)
	}
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/alerts", nil)
	list, _ := out["alerts"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["level"] != "wake" {
		t.Fatalf("backup failing level = %v, want wake", out)
	}
}

// A grouped skip alert's words name what held the server only to someone who
// can see that app.
func TestAlertSkipReasonNamesNoHiddenApp(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("set projects = %d %v", code, out)
	}
	var server, hidden string
	ctx := context.Background()
	_ = e.deps.Pool.QueryRow(ctx, `select id::text from servers where workspace_id = $1`, ws).Scan(&server)
	_ = e.deps.Pool.QueryRow(ctx, `select name from services where id = $1`, svc).Scan(&hidden)
	reason := "Skipped: " + hidden + "'s database base backup had been running on main-01 since 03:00 UTC, so this backup could not start."
	w, srv := uuid.MustParse(ws), uuid.MustParse(server)
	if err := e.deps.Alerts.Raise(ctx, alerts.Alert{WorkspaceID: &w, Kind: alerts.KindBackupGroup, SubjectKind: "server", SubjectID: uuid.New(), Name: "main-01",
		Severity: alerts.Action, Title: "Backups skipped on main-01", What: "main-01 skipped backups. " + reason, Matters: "Restore points grow older.", Todo: "Wait.",
		Detail: reason, Link: "/w/" + ws + "/backups", ServerID: &srv}); err != nil {
		t.Fatal(err)
	}
	text := func(c *http.Client) string {
		_, out := e.do(c, "GET", base+"/alerts?state=open", nil)
		b, _ := json.Marshal(out)
		return string(b)
	}
	if got := text(c); !strings.Contains(got, hidden+"'s database base backup") {
		t.Fatalf("admin does not read the holder: %s", got)
	}
	got := text(dev)
	if strings.Contains(got, hidden+"'s") || !strings.Contains(got, "another app's database base backup") {
		t.Fatalf("limited developer reads: %s", got)
	}
}

// ended resolves an open alert and moves it to began days ago, for minutes.
func (e *env) ended(t *testing.T, name string, began time.Time, minutes int) string {
	t.Helper()
	var id string
	if err := e.deps.Pool.QueryRow(context.Background(), `update alerts set state = 'resolved', opened_at = $2, resolved_at = $2::timestamptz + make_interval(mins => $3)
		where name = $1 and state = 'open' returning id::text`, name, began, minutes).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// An app's own alerts (#2530): those of its parts, its addresses, its limits
// and the server it runs on; never another app's.
func TestAlertsOfOneApp(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	ctx := context.Background()
	proj, env, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	otherID := other["id"].(string)
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select server_id::text from environments where id = $1`, env).Scan(&server)
	otherEnv, otherSvc, limit, away := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'away-01')`, []any{away, ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{otherEnv, ws, otherID, away}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'theirs', 'nginx')`, []any{otherSvc, ws, otherEnv}},
		{`insert into limits (id, workspace_id, project_id, environment_id, measure, direction, value, minutes, level) values ($1, $2, $3, $4, 'cpu_pct', 'above', 80, 5, 'today')`, []any{limit, ws, proj, env}},
	} {
		if _, err := e.deps.Pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	// The same trouble three times, the last still open.
	for _, d := range []int{40, 20, 5} {
		e.raise(t, ws, alerts.KindStopped, "service", svc, "web")
		e.ended(t, "web", now.AddDate(0, 0, -d), 12)
	}
	e.raise(t, ws, alerts.KindStopped, "service", svc, "web")
	e.raise(t, ws, alerts.KindLimit, "limit", limit, "its limit")
	e.raise(t, ws, alerts.KindServerSilent, "server", server, "its server")
	e.raise(t, ws, alerts.KindStopped, "service", otherSvc, "theirs")
	e.raise(t, ws, alerts.KindServerSilent, "server", away, "away-01")

	_, out := e.do(c, "GET", base+"/alerts?state=open&project="+proj, nil)
	got := alertNames(out)
	slices.Sort(got)
	if !slices.Equal(got, []string{"its limit", "its server", "web"}) {
		t.Fatalf("open alerts of the app = %v", got)
	}
	_, out = e.do(c, "GET", base+"/alerts?state=resolved&project="+proj+"&env="+env, nil)
	list := out["alerts"].([]any)
	if len(list) != 3 {
		t.Fatalf("ended alerts of the app = %v", alertNames(out))
	}
	// How often in the 30 days up to each, newest first: the one 40 days ago is out of the second's.
	for i, want := range []float64{2, 2, 1} {
		if a := list[i].(map[string]any); a["times"] != want || a["projectId"] != proj || a["environmentId"] != env {
			t.Errorf("ended %d = times %v, project %v, want %v times", i, a["times"], a["projectId"], want)
		}
	}
	if _, out := e.do(c, "GET", base+"/alerts?state=resolved&project="+proj+"&env="+otherEnv, nil); len(out["alerts"].([]any)) != 0 {
		t.Errorf("another copy's alerts = %v", alertNames(out))
	}

	// Someone who may not see the app learns nothing of it, its limit included.
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{otherID}}); code != 200 {
		t.Fatalf("set projects = %d %v", code, out)
	}
	if _, out := e.do(dev, "GET", base+"/alerts?state=open&project="+proj, nil); len(out["alerts"].([]any)) != 0 {
		t.Errorf("a hidden app's alerts = %v", alertNames(out))
	}
	if _, out := e.do(dev, "GET", base+"/alerts?state=open", nil); slices.Contains(alertNames(out), "its limit") {
		t.Errorf("a hidden app's limit is listed: %v", alertNames(out))
	}
	if code, _ := e.do(c, "GET", base+"/alerts?project=nonsense", nil); code != 404 {
		t.Errorf("a project that is none = %d, want 404", code)
	}
}

// One alert's story (#2530): when it began, who was told, and how it ended.
func TestAlertStory(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	ctx := context.Background()
	_, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	ch := uuid.NewString()
	if _, err := e.deps.Pool.Exec(ctx, `insert into notification_channels (id, workspace_id, kind, name, config, is_on) values ($1, $2, 'telegram', 'Ops', '{}', true)`, ch, ws); err != nil {
		t.Fatal(err)
	}
	e.raise(t, ws, alerts.KindStopped, "service", svc, "web")
	if _, err := e.deps.Pool.Exec(ctx, `update notification_outbox set sent_at = now() where channel_id = $1`, ch); err != nil {
		t.Fatal(err)
	}
	w := uuid.MustParse(ws)
	if err := e.deps.Alerts.Clear(ctx, &w, alerts.KindStopped, uuid.MustParse(svc)); err != nil {
		t.Fatal(err)
	}
	_, out := e.do(c, "GET", base+"/alerts?state=resolved", nil)
	id := out["alerts"].([]any)[0].(map[string]any)["id"].(string)

	code, one := e.do(c, "GET", base+"/alerts/"+id, nil)
	if code != 200 || one["alert"].(map[string]any)["name"] != "web" {
		t.Fatalf("one alert = %d %v", code, one)
	}
	var steps []string
	for _, x := range one["story"].([]any) {
		steps = append(steps, x.(map[string]any)["step"].(string))
	}
	if !slices.Equal(steps, []string{"began", "told", "ended"}) {
		t.Fatalf("story = %v", one["story"])
	}
	if told := one["story"].([]any)[1].(map[string]any); told["text"] != "Ops" {
		t.Errorf("told = %v", told)
	}
	if ended := one["story"].([]any)[2].(map[string]any); !strings.Contains(ended["text"].(string), "back after") {
		t.Errorf("ended = %v", ended)
	}

	// Another workspace, or someone who may not see the app, is told there is none.
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}})
	if code, _ := e.do(dev, "GET", base+"/alerts/"+id, nil); code != 404 {
		t.Errorf("a hidden app's alert = %d, want 404", code)
	}
	if code, _ := e.do(c, "GET", base+"/alerts/"+uuid.NewString(), nil); code != 404 {
		t.Errorf("no such alert = %d, want 404", code)
	}
}

// #2325: the rules turned off are listed, to those who may see what each is
// about, and turned back on.
func TestMutedRulesAreListed(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	proj, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	e.raise(t, ws, alerts.KindStopped, "service", svc, "web")
	mute := map[string]any{"kind": alerts.KindStopped, "subjectId": svc}
	if code, out := e.do(c, "POST", base+"/alerts/mute", mute); code != 200 {
		t.Fatalf("mute = %d %v", code, out)
	}
	list := func(who *http.Client) []any {
		t.Helper()
		code, out := e.do(who, "GET", base+"/alerts/mutes", nil)
		if code != 200 {
			t.Fatalf("mutes = %d %v", code, out)
		}
		return out["mutes"].([]any)
	}
	if got := list(c); len(got) != 1 || got[0].(map[string]any)["name"] != "web" || got[0].(map[string]any)["projectId"] != proj {
		t.Fatalf("mutes = %v", got)
	}
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("set projects = %d %v", code, out)
	}
	if got := list(dev); len(got) != 0 {
		t.Fatalf("someone who may not see the app is told %v", got)
	}
	if code, out := e.do(c, "DELETE", base+"/alerts/mute", mute); code != 200 {
		t.Fatalf("unmute = %d %v", code, out)
	}
	if got := list(c); len(got) != 0 {
		t.Fatalf("after turning it on = %v", got)
	}
}

// More lists at once than the pool has connections all get an answer: one
// that held its rows open while asking for more would wait for the others.
func TestAlertListsAtOnce(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	e.raise(t, ws, alerts.KindStopped, "service", uuid.NewString(), "web")
	c.Timeout = 30 * time.Second
	var wg sync.WaitGroup
	for range 4 * int(e.deps.Pool.Config().MaxConns) {
		wg.Go(func() {
			res, err := c.Get(e.srv.URL + "/api/v1/workspaces/" + ws + "/alerts")
			if err != nil {
				t.Error(err)
				return
			}
			_ = res.Body.Close()
			if res.StatusCode != 200 {
				t.Errorf("status %d", res.StatusCode)
			}
		})
	}
	wg.Wait()
}
