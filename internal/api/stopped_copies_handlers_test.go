// Tests for the last lines of copies that stopped (#960): masked like every
// output, developers and above only, scoped to the workspace, 7 days.
package api_test

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestStoppedCopiesAreMaskedAndScoped(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	e.do(c, "POST", base+"/environments/"+envID+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_hidden_value", "secret": true, "serviceId": svc})
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	code := 1
	now := time.Now().UTC()
	if err := metrics.InsertStoppedCopies(ctx, e.deps.Pool, server, []proto.StoppedCopy{
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-2", At: now.Add(-time.Hour), ExitCode: &code, Lines: []proto.LogLine{
			{At: now.Add(-time.Hour), Text: "connecting with sk_live_hidden_value"},
			{At: now.Add(-time.Hour), Text: "Error: could not connect, exiting"},
		}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	// A copy from 8 days ago is past its 7 days and is not shown even before the nightly clean-up.
	if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, lines, bytes)
		values ($1, 'ss-1-aaaaaaaa-1', $2, $3, '[{"at":"2026-01-01T00:00:00Z","text":"too old"}]', 7)`, svc, now.Add(-8*24*time.Hour), server); err != nil {
		t.Fatal(err)
	}
	path := base + "/projects/" + proj + "/logs/stopped?env=production"
	raw := e.raw(c, path)
	if strings.Contains(raw, "sk_live_hidden_value") || strings.Contains(raw, "too old") {
		t.Fatalf("answer shows a secret or a copy older than 7 days: %s", raw)
	}
	code2, out := e.do(c, "GET", path, nil)
	copies, _ := out["copies"].([]any)
	if code2 != 200 || len(copies) != 1 {
		t.Fatalf("stopped = %d %v, want one copy", code2, out)
	}
	cp := copies[0].(map[string]any)
	lines := cp["lines"].([]any)
	if cp["part"] != "web" || cp["copy"] != float64(2) || cp["exitCode"] != float64(1) || len(lines) != 2 ||
		!strings.Contains(lines[0].(map[string]any)["text"].(string), "[hidden]") || lines[1].(map[string]any)["level"] != "error" {
		t.Fatalf("copy = %v", cp)
	}
	// A viewer cannot read output.
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "GET", path, nil); code != 403 {
		t.Fatalf("viewer = %d, want 403", code)
	}
	// An app of another workspace is not found.
	if code, _ := e.do(c, "GET", base+"/projects/"+uuid.NewString()+"/logs/stopped", nil); code != 404 {
		t.Fatalf("unknown app = %d, want 404", code)
	}
}

// One answer is capped in rows and in bytes, newest first, so many parts with
// many copies cannot make an answer of tens of megabytes (#1014).
func TestStoppedCopiesAnswerIsCapped(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	big := strings.Repeat("x", 60<<10)
	for i := range 120 {
		at := now.Add(-time.Duration(i) * time.Minute)
		if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, lines, bytes)
			values ($1, $2, $3, $4, $5::jsonb, $6)`, svc, "ss-1-aaaaaaaa-"+strconv.Itoa(i+1), at, server,
			`[{"at":"`+at.Format(time.RFC3339)+`","text":"`+big+`"}]`, len(big)); err != nil {
			t.Fatal(err)
		}
	}
	raw := e.raw(c, "/api/v1/workspaces/"+ws+"/projects/"+proj+"/logs/stopped?env=production")
	if len(raw) > 3<<20 {
		t.Fatalf("the answer is %d bytes, want at most about 2 MiB of text", len(raw))
	}
	if n := strings.Count(raw, `"stoppedAt"`); n < 1 || n > 40 {
		t.Fatalf("%d copies in the answer, want the newest few under the byte cap", n)
	}
	if !strings.Contains(raw, "ss-1-aaaaaaaa-1\"") && !strings.Contains(raw, `"ss-1-aaaaaaaa-1"`) {
		t.Fatal("the newest copy is not in the answer")
	}
}

// A secret rotated after a copy stopped is still hidden: the line was masked
// with the secrets of its day when stored (#1014).
func TestStoppedCopiesAreMaskedWhenStored(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	e.do(c, "POST", base+"/environments/"+envID+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_first_value", "secret": true, "serviceId": svc})
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	clean := func(ctx context.Context, s uuid.UUID) (func(string) string, error) {
		return func(t string) string { return strings.ReplaceAll(t, "sk_live_first_value", "[hidden]") }, nil
	}
	now := time.Now().UTC()
	if err := metrics.InsertStoppedCopies(ctx, e.deps.Pool, server, []proto.StoppedCopy{
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-2", At: now.Add(-time.Hour), Lines: []proto.LogLine{
			{At: now.Add(-time.Hour), Text: "connecting with sk_live_first_value"},
		}},
	}, clean); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := e.deps.Pool.QueryRow(ctx, `select lines::text from stopped_copies where service_id = $1`, svc).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "sk_live_first_value") || !strings.Contains(stored, "[hidden]") {
		t.Fatalf("stored lines = %s, want the secret hidden when stored", stored)
	}
	_ = proj
}

// Parts that keep crashing cannot hide another part's stopped copies, and the
// answer says some were left out (#1026).
func TestStoppedCopiesHaveACapPerPart(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, other := e.do(c, "POST", base+"/environments/"+envID+"/services", map[string]any{"name": "worker", "image": "nginx"})
	quiet := other["id"].(string)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	put := func(part string, n int, at time.Time) {
		if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, lines, bytes)
			values ($1, $2, $3, $4, '[{"at":"2026-11-29T00:00:00Z","text":"boom"}]', 4)`, part, "ss-1-aaaaaaaa-"+strconv.Itoa(n), at, server); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 20 { // the crashing part: 20 copies, all newer than the worker's
		put(svc, i+1, now.Add(-time.Duration(i)*time.Minute))
	}
	put(quiet, 1, now.Add(-time.Hour))
	code, out := e.do(c, "GET", base+"/projects/"+proj+"/logs/stopped?env=production", nil)
	copies, _ := out["copies"].([]any)
	web, worker := 0, 0
	for _, x := range copies {
		switch x.(map[string]any)["part"] {
		case "web":
			web++
		case "worker":
			worker++
		}
	}
	if code != 200 || web != 10 || worker != 1 || out["truncated"] != true {
		t.Fatalf("code %d: %d web, %d worker copies, truncated %v; want 10, 1, true", code, web, worker, out["truncated"])
	}
	// Nothing left out: the flag stays false.
	if _, err := e.deps.Pool.Exec(ctx, `delete from stopped_copies where service_id = $1 and container <> 'ss-1-aaaaaaaa-1'`, svc); err != nil {
		t.Fatal(err)
	}
	_, out = e.do(c, "GET", base+"/projects/"+proj+"/logs/stopped?env=production", nil)
	if out["truncated"] != false {
		t.Fatalf("truncated = %v, want false", out["truncated"])
	}
}

// Replaced copies that wrote nothing have their own share of a part's rows, so a part deployed
// often does not hide its older crash copy (#1786 review).
func TestEmptyReplacedCopiesDoNotHideACrashCopy(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i := range 12 {
		if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, replaced, lines, bytes)
			values ($1, $2, $3, $4, true, '[]', 0)`, svc, "ss-1-aaaaaaaa-"+strconv.Itoa(i+10), now.Add(-time.Duration(i)*time.Minute), server); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, lines, bytes)
		values ($1, 'ss-1-aaaaaaaa-1', $2, $3, '[{"at":"2026-11-29T00:00:00Z","text":"boom"}]', 4)`, svc, now.Add(-time.Hour), server); err != nil {
		t.Fatal(err)
	}
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/projects/"+proj+"/logs/stopped?env=production", nil)
	crash := 0
	for _, x := range out["copies"].([]any) {
		if len(x.(map[string]any)["lines"].([]any)) > 0 {
			crash++
		}
	}
	if crash != 1 {
		t.Fatalf("%d copies with lines in the answer, want the crash copy", crash)
	}
}

// One part's older copies give way once its own bytes pass the per-part cap,
// so a part with big output cannot fill the answer (#1032). Without the cap
// all five 100 KB copies would be shown; with it only the newest two fit in 256 KB.
func TestStoppedCopiesHaveAByteCapPerPart(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	big := strings.Repeat("x", 100<<10)
	for i := range 5 {
		at := now.Add(-time.Duration(i) * time.Minute)
		if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, lines, bytes)
			values ($1, $2, $3, $4, $5::jsonb, $6)`, svc, "ss-1-aaaaaaaa-"+strconv.Itoa(i+1), at, server,
			`[{"at":"`+at.Format(time.RFC3339)+`","text":"`+big+`"}]`, len(big)); err != nil {
			t.Fatal(err)
		}
	}
	code, out := e.do(c, "GET", base+"/projects/"+proj+"/logs/stopped?env=production", nil)
	copies, _ := out["copies"].([]any)
	if code != 200 || len(copies) != 2 {
		t.Fatalf("code %d: %d copies, want the newest 2 under the 256 KB part cap", code, len(copies))
	}
}

// A copy that dies is often restarted in place by Docker, or writes nothing as
// it is killed for memory: no stopped copy is kept, so the answer also says
// each death of the last 7 days, newest first, so Logs can say where it
// stopped (#1785). Another environment's deaths are not shown.
func TestStoppedAnswerSaysEachDeath(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	// A part of the app's staging copy, on the same server, dies too: not production's.
	base := "/api/v1/workspaces/" + ws
	_, stg := e.do(c, "POST", base+"/projects/"+proj+"/environments", map[string]any{"name": "staging", "serverId": server.String()})
	_, other := e.do(c, "POST", base+"/environments/"+stg["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx"})
	otherID, _ := other["id"].(string)
	if otherID == "" {
		t.Fatalf("staging part = %v", other)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := metrics.InsertDeaths(ctx, e.deps.Pool, server, []proto.Death{
		{ServiceID: otherID, Container: "ss-2-bbbbbbbb-1", At: now.Add(-time.Minute), ExitCode: 1},
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: now.Add(-time.Hour), ExitCode: 137, OOMKilled: true},
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: now.Add(-2 * time.Hour), ExitCode: 0, ExitUnknown: true},
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: now.Add(-8 * 24 * time.Hour), ExitCode: 1},
	}); err != nil {
		t.Fatal(err)
	}
	code, out := e.do(c, "GET", base+"/projects/"+proj+"/logs/stopped?env=production", nil)
	deaths, _ := out["deaths"].([]any)
	if code != 200 || len(deaths) != 2 {
		t.Fatalf("stopped = %d %v, want the two deaths of the last 7 days", code, out)
	}
	d := deaths[0].(map[string]any)
	if d["serviceId"] != svc || d["part"] != "web" || d["container"] != "ss-1-aaaaaaaa-1" || d["copy"] != float64(1) ||
		d["exitCode"] != float64(137) || d["oomKilled"] != true {
		t.Fatalf("newest death = %v", d)
	}
	if at, _ := time.Parse(time.RFC3339, d["at"].(string)); !at.Equal(now.Add(-time.Hour)) {
		t.Fatalf("death at %v, want %v", d["at"], now.Add(-time.Hour))
	}
	if older := deaths[1].(map[string]any); older["exitCode"] != nil || older["oomKilled"] != false {
		t.Fatalf("a death whose end was not seen = %v, want no exit code", older)
	}
}

// #1786: the deaths are asked for by time. A part that restarts every minute fills its 60
// newest in an hour, so a search of an earlier time still gets the deaths of that time.
func TestStoppedAnswerFollowsTheSearchedTime(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	var loop []proto.Death
	for i := 1; i <= 70; i++ {
		loop = append(loop, proto.Death{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: now.Add(-time.Duration(i) * time.Minute), ExitCode: 1})
	}
	earlier := now.Add(-3 * 24 * time.Hour)
	loop = append(loop, proto.Death{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: earlier, ExitCode: 137})
	if err := metrics.InsertDeaths(ctx, e.deps.Pool, server, loop); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + ws + "/projects/" + proj + "/logs/stopped?env=production"
	q := "&from=" + earlier.Add(-5*time.Minute).Format(time.RFC3339) + "&to=" + earlier.Add(5*time.Minute).Format(time.RFC3339)
	code, out := e.do(c, "GET", base+q, nil)
	deaths, _ := out["deaths"].([]any)
	if code != 200 || len(deaths) != 1 || deaths[0].(map[string]any)["exitCode"] != float64(137) {
		t.Fatalf("deaths = %d %v, want the one death in the time asked for", code, out["deaths"])
	}
}

// #1795: a stopped copy and a death say the copy's last peak and its limit
// when the memory lines kept them, so Logs can say "after using 740 MB of its
// 768 MB"; a copy with no memory line says neither.
func TestStoppedAnswerSaysTheCopysPeakAndLimit(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	code := 1
	if err := metrics.InsertStoppedCopies(ctx, e.deps.Pool, server, []proto.StoppedCopy{
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: now.Add(-time.Hour), ExitCode: &code, Lines: []proto.LogLine{{At: now.Add(-time.Hour), Text: "bye"}}},
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-2", At: now.Add(-2 * time.Hour), ExitCode: &code, Lines: []proto.LogLine{{At: now.Add(-2 * time.Hour), Text: "bye"}}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := metrics.InsertDeaths(ctx, e.deps.Pool, server, []proto.Death{
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: now.Add(-time.Hour), ExitCode: 1},
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-3", At: now.Add(-3 * time.Hour), ExitCode: 1},
	}); err != nil {
		t.Fatal(err)
	}
	mem := func(container string, started time.Time, at time.Time, peak int64) {
		if _, err := e.deps.Pool.Exec(ctx, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes)
			values ($1, $2, $3, $4, 60, date_trunc('minute', $5::timestamptz), 100, $6, 805306368)`, svc, server, container, started, at, peak); err != nil {
			t.Fatal(err)
		}
	}
	// -1: a run before the one that died (its own start), then the dying run's two minutes.
	mem("ss-1-aaaaaaaa-1", now.Add(-5*time.Hour), now.Add(-4*time.Hour), 900<<20)
	mem("ss-1-aaaaaaaa-1", now.Add(-90*time.Minute), now.Add(-70*time.Minute), 500<<20)
	mem("ss-1-aaaaaaaa-1", now.Add(-90*time.Minute), now.Add(-61*time.Minute), 740<<20)
	base := "/api/v1/workspaces/" + ws
	status, out := e.do(c, "GET", base+"/projects/"+proj+"/logs/stopped?env=production", nil)
	if status != 200 {
		t.Fatalf("stopped = %d %v", status, out)
	}
	byName := func(list []any, container string) map[string]any {
		for _, x := range list {
			if m := x.(map[string]any); m["container"] == container {
				return m
			}
		}
		t.Fatalf("no %s in %v", container, list)
		return nil
	}
	copies, deaths := out["copies"].([]any), out["deaths"].([]any)
	cp := byName(copies, "ss-1-aaaaaaaa-1")
	if cp["peakBytes"] != float64(740<<20) || cp["limitBytes"] != float64(768<<20) {
		t.Fatalf("copy = %v, want the last run's 740 MB peak of 768 MB", cp)
	}
	if d := byName(deaths, "ss-1-aaaaaaaa-1"); d["peakBytes"] != float64(740<<20) || d["limitBytes"] != float64(768<<20) {
		t.Fatalf("death = %v, want the same", d)
	}
	for _, m := range []map[string]any{byName(copies, "ss-1-aaaaaaaa-2"), byName(deaths, "ss-1-aaaaaaaa-3")} {
		if _, ok := m["peakBytes"]; ok {
			t.Fatalf("%v: a copy with no memory lines says no peak", m)
		}
	}
}

// #1795: the peak of a copy that died and never came back arrives as a final
// peak after its last sample, and the stopped answer says it for that run.
func TestStoppedAnswerSaysAFinalPeak(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	started := now.Add(-time.Hour)
	code := 1
	if err := metrics.InsertStoppedCopies(ctx, e.deps.Pool, server, []proto.StoppedCopy{
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-1", At: now.Add(-time.Minute), ExitCode: &code, Lines: []proto.LogLine{{At: now.Add(-time.Minute), Text: "bye"}}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	cs := []proto.CopyMem{{Name: "ss-1-aaaaaaaa-1", StartedAt: started, MemBytes: 200 << 20, MemLimitBytes: 768 << 20}}
	if err := metrics.InsertContainers(ctx, e.deps.Pool, server, now.Add(-2*time.Minute), []proto.ContainerSample{{ServiceID: svc, MemBytes: 200 << 20, Copies: cs}}); err != nil {
		t.Fatal(err)
	}
	if err := metrics.InsertPeakFinals(ctx, e.deps.Pool, server, []proto.PeakFinal{{ServiceID: svc, Name: "ss-1-aaaaaaaa-1", StartedAt: started, PeakBytes: 740 << 20}}); err != nil {
		t.Fatal(err)
	}
	_, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/projects/"+proj+"/logs/stopped?env=production", nil)
	cp := out["copies"].([]any)[0].(map[string]any)
	if cp["peakBytes"] != float64(740<<20) || cp["limitBytes"] != float64(768<<20) {
		t.Fatalf("copy = %v, want the final 740 MB of 768 MB", cp)
	}
}

// A search far back asks for its own time, and the copies are limited by it too, so the newest
// ones do not take every place: older stopped and replaced copies in the time searched show (#1852).
func TestStoppedCopiesFollowTheTimeSearched(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	put := func(n int, at time.Time, replaced bool, lines string) {
		if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, replaced, lines, bytes)
			values ($1, $2, $3, $4, $5, $6::jsonb, 4)`, svc, "ss-1-aaaaaaaa-"+strconv.Itoa(n), at, server, replaced, lines); err != nil {
			t.Fatal(err)
		}
	}
	line := func(at time.Time) string { return `[{"at":"` + at.Format(time.RFC3339) + `","text":"boom"}]` }
	for i := range 12 { // the newest copies, which would fill the part's 10 places
		at := now.Add(-time.Duration(i+1) * time.Minute)
		put(i+100, at, false, line(at.Add(-time.Second)))
		put(i+200, at, true, "[]")
	}
	then := now.Add(-3 * 24 * time.Hour)
	for i := range 3 { // three days back: one that stopped, one replaced
		at := then.Add(-time.Duration(i) * time.Minute)
		put(i+1, at, false, line(at.Add(-time.Second)))
		put(i+10, at, true, "[]")
	}
	q := "/api/v1/workspaces/" + ws + "/projects/" + proj + "/logs/stopped?env=production&from=" +
		url.QueryEscape(then.Add(-time.Hour).Format(time.RFC3339)) + "&to=" + url.QueryEscape(then.Add(time.Hour).Format(time.RFC3339))
	code, out := e.do(c, "GET", q, nil)
	crash, replaced := 0, 0
	for _, x := range out["copies"].([]any) {
		m := x.(map[string]any)
		at, _ := time.Parse(time.RFC3339, m["stoppedAt"].(string))
		if at.After(then.Add(time.Hour)) {
			t.Fatalf("a copy from %v is outside the time searched", at)
		}
		if m["replaced"] == true {
			replaced++
		} else {
			crash++
		}
	}
	if code != 200 || crash != 3 || replaced != 3 || out["truncated"] != false {
		t.Fatalf("code %d: %d stopped, %d replaced, truncated %v; want 3, 3, false (the time searched only)", code, crash, replaced, out["truncated"])
	}
}

// The 100 rows of one answer go first to copies that wrote lines: parts deployed often, whose
// replaced copies wrote nothing, do not push an older crash copy out (#1859).
func TestEmptyReplacedCopiesOfManyPartsDoNotFillTheAnswer(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for p := range 11 { // eleven silent parts, ten replaced copies each: 110 empty rows
		_, o := e.do(c, "POST", base+"/environments/"+envID+"/services", map[string]any{"name": "quiet" + strconv.Itoa(p), "image": "nginx"})
		id := o["id"].(string)
		for i := range 10 {
			if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, replaced, lines, bytes)
				values ($1, $2, $3, $4, true, '[]', 0)`, id, "ss-1-aaaaaaaa-"+strconv.Itoa(i+10), now.Add(-time.Duration(i+1)*time.Minute), server); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := range 3 { // the crash copies are older than every empty one
		at := now.Add(-time.Duration(i+1) * time.Hour)
		if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, lines, bytes)
			values ($1, $2, $3, $4, $5::jsonb, 4)`, svc, "ss-1-aaaaaaaa-"+strconv.Itoa(i+1), at, server,
			`[{"at":"`+at.Add(-time.Second).Format(time.RFC3339)+`","text":"boom"}]`); err != nil {
			t.Fatal(err)
		}
	}
	_, out := e.do(c, "GET", base+"/projects/"+proj+"/logs/stopped?env=production", nil)
	copies := out["copies"].([]any)
	crash := 0
	for _, x := range copies {
		if len(x.(map[string]any)["lines"].([]any)) > 0 {
			crash++
		}
	}
	if crash != 3 || len(copies) != 100 || out["truncated"] != true {
		t.Fatalf("%d crash copies of %d, truncated %v; want 3 of 100, true", crash, len(copies), out["truncated"])
	}
	// Newest first, as before.
	for i := 1; i < len(copies); i++ {
		a, _ := time.Parse(time.RFC3339Nano, copies[i-1].(map[string]any)["stoppedAt"].(string))
		b, _ := time.Parse(time.RFC3339Nano, copies[i].(map[string]any)["stoppedAt"].(string))
		if b.After(a) {
			t.Fatalf("copy %d is newer than the one before it", i)
		}
	}
}
