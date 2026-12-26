// Tests for the servers API: listing with status, metrics ranges, and server actions.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
)

// newServerEnv is newEnv plus the servers, projects and deploy APIs. No
// helper is connected: deploys fail at their first step.
func newServerEnv(t *testing.T) *env {
	t.Helper()
	return newServerEnvWith(t, nil)
}

// healthyServer finishes every deploy step at once, as a working server would.
type healthyServer struct {
	eng *deploys.Engine
	tun *fleet.Tunnels
	// stall, when it says true for a job, leaves that job unanswered, so the
	// deploy it belongs to keeps running.
	stall func(proto.Job) bool
	// refuse, when it says true for a job, answers that it failed.
	refuse func(proto.Job) bool
}

// SendFrame repeats tunnel bytes back, like a database that echoes.
func (h *healthyServer) SendFrame(_ context.Context, server uuid.UUID, id uint32, p []byte) error {
	back := append([]byte(nil), p...)
	go h.tun.Frame(server, id, back)
	return nil
}

func (h *healthyServer) Send(_ context.Context, server uuid.UUID, typ string, body any) error {
	if typ == proto.TypeJob {
		j := body.(proto.Job)
		if h.stall != nil && h.stall(j) {
			return nil
		}
		go func() {
			raw, _ := json.Marshal(proto.JobResult{ID: j.ID, OK: h.refuse == nil || !h.refuse(j), Step: string(j.Kind)})
			h.eng.HandleMessage(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeJobResult, Body: raw})
		}()
	}
	return nil
}

// newHealthyEnv is newServerEnv with a server that finishes every deploy step.
func newHealthyEnv(t *testing.T) *env {
	t.Helper()
	return newServerEnvWith(t, &healthyServer{})
}

func newServerEnvWith(t *testing.T, healthy *healthyServer) *env {
	t.Helper()
	return newServerEnvChange(t, healthy, nil)
}

// newServerEnvChange is newServerEnvWith with change applied to the
// dependencies before the router is made.
func newServerEnvChange(t *testing.T, healthy *healthyServer, change func(*api.Deps)) *env {
	t.Helper()
	return newServerEnvEngine(t, healthy, change, nil)
}

// newServerEnvEngine is newServerEnvChange with engine applied to the deploy
// engine's dependencies before it is made.
func newServerEnvEngine(t *testing.T, healthy *healthyServer, change func(*api.Deps), engine func(*deploys.EngineDeps)) *env {
	t.Helper()
	e := newEnv(t)
	e.srv.Close()
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "m"))
	ca, err := pki.LoadOrCreateCA(context.Background(), e.deps.Pool, box)
	if err != nil {
		t.Fatal(err)
	}
	e.deps.Servers = servers.NewStore(e.deps.Pool)
	e.deps.Actions = actions.NewRegistry(e.deps.Pool) // NewRouter registers the workspace actions again
	servers.RegisterActions(e.deps.Actions, servers.ActionDeps{
		Store: e.deps.Servers, CA: ca, PublicURL: e.deps.PublicURL, HelperPublicURL: "https://control.example.com:7443",
		// Every helper is connected, and clearing a build cache frees 5 GiB.
		Connected:       func(uuid.UUID) bool { return true },
		ClearBuildCache: func(context.Context, uuid.UUID) (int64, error) { return 5 << 30, nil },
		ClearDisk: func(context.Context, uuid.UUID, []string) (proto.DiskCleared, error) {
			return proto.DiskCleared{}, nil
		},
	})
	var hub deploys.Sender = fleet.NewHub(fleet.Deps{Pool: e.deps.Pool, Servers: e.deps.Servers})
	if healthy != nil {
		hub = healthy
	}
	engDeps := deploys.EngineDeps{Pool: e.deps.Pool, Box: e.deps.Box, Hub: hub}
	if engine != nil {
		engine(&engDeps)
	}
	eng, err := deploys.NewEngine(context.Background(), engDeps)
	if err != nil {
		t.Fatal(err)
	}
	var frames fleet.FrameSender = fleet.NewHub(fleet.Deps{Pool: e.deps.Pool, Servers: e.deps.Servers})
	if healthy != nil {
		healthy.eng = eng
		frames = healthy
	}
	e.deps.Tunnels = fleet.NewTunnels(frames)
	e.deps.Logs = fleet.NewLogs(frames)
	if healthy != nil {
		healthy.tun = e.deps.Tunnels
	}
	eng.RegisterActions(e.deps.Actions)
	e.deps.Engine = eng
	if change != nil {
		change(&e.deps)
	}
	e.srv = httptest.NewServer(api.NewRouter(e.deps))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) addServer(t *testing.T, ws, name string, lastSeen *time.Time) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := e.deps.Pool.Exec(context.Background(),
		`insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, disk_total_bytes, last_seen_at, cert_serial)
		 values ($1, $2, $3, 4, 8589934592, 171798691840, $4, 'ab')`, id, uuid.MustParse(ws), name, lastSeen); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestServerAPI_ListIncludesStatusSentence(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	seen := time.Now().Add(-3 * time.Second)
	id := e.addServer(t, ws, "edge-01", &seen)
	_ = metrics.Insert(context.Background(), e.deps.Pool, id, proto.Metrics{At: time.Now(), CPUPct: 42, MemUsedBytes: 4 << 30, DiskUsedBytes: 100 << 30})
	e.addServer(t, ws, "new-01", nil)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers", nil)
	if code != 200 {
		t.Fatalf("list = %d %v", code, out)
	}
	items := out["servers"].([]any)
	if len(items) != 2 {
		t.Fatalf("servers = %v", items)
	}
	first := items[0].(map[string]any) // ordered by name: edge-01 first
	if first["status"] != "online" || first["statusSentence"] == "" || first["latest"].(map[string]any)["cpuPct"] != 42.0 {
		t.Fatalf("edge-01 = %v", first)
	}
	if second := items[1].(map[string]any); second["status"] != "waiting" || second["latest"] != nil {
		t.Fatalf("new-01 = %v", second)
	}
}

func TestServerAPI_OtherWorkspace404(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	id := e.addServer(t, ws, "edge-01", nil)
	_, out := e.do(owner, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	chidi := e.client()
	_, acc := e.do(chidi, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(out), "password": "chidi long password"})
	okWS := acc["workspace"].(map[string]any)["id"].(string)
	for _, path := range []string{
		"/api/v1/workspaces/" + okWS + "/servers/" + id.String(),
		"/api/v1/workspaces/" + okWS + "/servers/" + id.String() + "/metrics?range=1h",
	} {
		if code, out := e.do(chidi, "GET", path, nil); code != 404 {
			t.Fatalf("%s = %d %v, want 404", path, code, out)
		}
	}
	if code, _ := e.do(chidi, "DELETE", "/api/v1/workspaces/"+okWS+"/servers/"+id.String(), nil); code != 404 {
		t.Fatalf("delete other workspace's server = %d, want 404", code)
	}
}

func TestServerAPI_MetricsRange(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	id := e.addServer(t, ws, "edge-01", nil)
	_ = metrics.Insert(context.Background(), e.deps.Pool, id, proto.Metrics{At: time.Now(), CPUPct: 12})
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers/"+id.String()+"/metrics?range=1h", nil)
	if code != 200 || len(out["times"].([]any)) != 60 || len(out["cpuPct"].([]any)) != 60 {
		t.Fatalf("metrics = %d %v", code, out)
	}
	peak, _ := out["peak"].(map[string]any)
	if cpu, _ := peak["cpuPct"].([]any); len(cpu) != 60 || cpu[59] == nil || cpu[59].(float64) != 12 {
		t.Fatalf("peak = %v, want 60 points ending at 12", peak["cpuPct"])
	}
	if code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers/"+id.String()+"/metrics?range=2y", nil); code != 422 {
		t.Fatalf("bad range = %d %v", code, out)
	}
	// Not filling yet: no forecast. Then 8 days of 10 GB a day on a 100 GB disk at 50 GB: about 5 days.
	if v, ok := out["fullInDays"]; !ok || v != nil {
		t.Fatalf("fullInDays without history = %v %v", v, ok)
	}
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
	_ = metrics.Insert(ctx, e.deps.Pool, id, proto.Metrics{At: time.Now(), DiskUsedBytes: 50e9})
	_, out = e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers/"+id.String()+"/metrics?range=1h", nil)
	if d, _ := out["fullInDays"].(float64); d < 4.99 || d > 5.01 {
		t.Fatalf("fullInDays = %v", out["fullInDays"])
	}
}

func TestServerAPI_ViewerCannotCreateJoinCode403(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, inv := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "viewer@x.example", "role": "viewer"})
	viewer := e.client()
	e.do(viewer, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "viewer long password"})
	if code, out := e.do(viewer, "POST", "/api/v1/workspaces/"+ws+"/servers/join-codes", map[string]any{"name": "x"}); code != 403 {
		t.Fatalf("viewer join code = %d %v", code, out)
	}
	if code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/servers/join-codes", map[string]any{"name": "edge-01"}); code != 200 || out["command"] == nil {
		t.Fatalf("owner join code = %d %v", code, out)
	}
	if code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/servers/join-codes", map[string]any{"name": ""}); code != 422 {
		t.Fatalf("empty name = %d %v", code, out)
	}
}

func TestServerAPI_RenameAndRemove(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	id := e.addServer(t, ws, "edge-01", nil)
	base := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	if code, out := e.do(c, "PATCH", base, map[string]any{"name": "edge-london"}); code != 200 {
		t.Fatalf("rename = %d %v", code, out)
	}
	if _, out := e.do(c, "GET", base, nil); out["name"] != "edge-london" {
		t.Fatalf("after rename = %v", out)
	}
	if code, out := e.do(c, "DELETE", base, nil); code != 200 {
		t.Fatalf("remove = %d %v", code, out)
	}
	if code, _ := e.do(c, "GET", base, nil); code != 404 {
		t.Fatalf("removed server still readable: %d", code)
	}
}

func TestServerAPI_ShowsVersions(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	id := e.addServer(t, ws, "main-01", nil)
	_, _ = e.deps.Pool.Exec(context.Background(), `update servers set agent_version = 'v0.2.0', docker_version = '29.9.3', caddy_version = 'v2.11.7' where id = $1`, id)
	raw := e.raw(c, "/api/v1/workspaces/"+ws+"/servers/"+id.String())
	for _, want := range []string{`"agentVersion":"v0.2.0"`, `"dockerVersion":"29.9.3"`, `"caddyVersion":"v2.11.7"`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("server = %s, missing %s", raw, want)
		}
	}
}

// A helper that reached the control server through an older address, because
// the new one failed, is said so on its server (issue 882); one that did not is
// not.
func TestServerAPI_ShowsAHelperOnTheOldAddress(t *testing.T) {
	var fallback bool
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.HelperLink = func(uuid.UUID) *proto.LinkNote {
			if !fallback {
				return nil
			}
			return &proto.LinkNote{Using: "wss://49-12-188-31.sslip.io:7443/connect", Wanted: "wss://panel.example.com:7443/connect", Why: "no such host"}
		}
	})
	c, ws := e.admin()
	id := e.addServer(t, ws, "main-01", nil)
	url := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	if raw := e.raw(c, url); strings.Contains(raw, "helperLink") {
		t.Fatalf("server on the new address shows a note: %s", raw)
	}
	fallback = true
	raw := e.raw(c, url)
	for _, want := range []string{`"helperLink"`, `"using":"wss://49-12-188-31.sslip.io:7443/connect"`, `"wanted":"wss://panel.example.com:7443/connect"`, `"why":"no such host"`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("server = %s, missing %s", raw, want)
		}
	}
}

// A connected server says how fast its helper answers, and the address it
// connects from; one not connected says neither (V7, servers).
func TestServerAPI_ShowsHowFastTheHelperAnswersAndItsAddress(t *testing.T) {
	var connected bool
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.HelperAnswersIn = func(uuid.UUID) (time.Duration, bool) { return 42*time.Millisecond + 300*time.Microsecond, connected }
	})
	owner, ws := e.admin()
	id := e.addServer(t, ws, "main-01", nil)
	_, _ = e.deps.Pool.Exec(context.Background(), `update servers set public_ip = '203.0.113.7' where id = $1`, id)
	url := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	_, out := e.do(owner, "GET", url, nil)
	if _, ok := out["answersInMs"]; ok {
		t.Fatalf("an unconnected server shows a time: %v", out)
	}
	if out["ip"] != "203.0.113.7" {
		t.Fatalf("ip = %v, want 203.0.113.7", out["ip"])
	}
	connected = true
	_, out = e.do(owner, "GET", url, nil)
	if out["answersInMs"] != float64(42) {
		t.Fatalf("answersInMs = %v, want 42", out["answersInMs"])
	}
}

// A server whose Docker Engine is behind the current release says so (#92).
func TestServerAPI_DockerBehind(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	_, _ = e.deps.Pool.Exec(context.Background(), `update servers set docker_version = '27.0.1' where id = $1`, srv)
	_, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/servers/"+srv.String(), nil)
	if out["dockerBehind"] != true || out["dockerCurrent"] != servers.DockerCurrent {
		t.Fatalf("server = %v", out)
	}
}

// A server's page shows its build limits beside the defaults for its size,
// and an admin can change them and put them back.
func TestServerAPI_BuildLimits(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	id := e.addServer(t, ws, "edge-01", nil) // 4 CPUs, 8 GiB of memory, a 160 GiB disk
	base := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	const gib = float64(1 << 30)
	builds := func() map[string]any {
		t.Helper()
		code, out := e.do(c, "GET", base, nil)
		b, ok := out["builds"].(map[string]any)
		if code != 200 || !ok {
			t.Fatalf("server = %d %v, want a builds block", code, out)
		}
		return b
	}

	b := builds()
	limits, defaults := b["limits"].(map[string]any), b["defaults"].(map[string]any)
	if limits["cpu"] != 2.0 || limits["memoryBytes"] != float64(int64(8*gib)*2/5) || limits["slots"] != 1.0 || limits["cacheBytes"] != 16*gib {
		t.Fatalf("limits = %v", limits)
	}
	if !reflect.DeepEqual(limits, defaults) {
		t.Fatalf("with nothing saved the limits %v differ from the defaults %v", limits, defaults)
	}
	if running, ok := b["running"].([]any); !ok || len(running) != 0 || b["cacheUsedBytes"] != 0.0 {
		t.Fatalf("builds = %v, want no running builds and an empty cache", b)
	}

	if code, out := e.do(c, "PUT", base+"/build-limits", map[string]any{"memoryBytes": 4 * gib, "cpu": 3}); code != 200 {
		t.Fatalf("set = %d %v", code, out)
	}
	b = builds()
	if got := b["limits"].(map[string]any); got["memoryBytes"] != 4*gib || got["cpu"] != 3.0 || got["slots"] != 1.0 || got["cacheBytes"] != 16*gib {
		t.Fatalf("after set, limits = %v", got)
	}
	if !reflect.DeepEqual(b["defaults"], any(defaults)) {
		t.Fatalf("the defaults moved: %v", b["defaults"])
	}
	if code, out := e.do(c, "PUT", base+"/build-limits", map[string]any{"memoryBytes": 100}); code != 422 || !strings.Contains(errMessage(out), "at least 1 GB") {
		t.Fatalf("too little memory = %d %v", code, out)
	}

	if code, out := e.do(c, "DELETE", base+"/build-limits", nil); code != 200 {
		t.Fatalf("reset = %d %v", code, out)
	}
	if got := builds()["limits"]; !reflect.DeepEqual(got, any(defaults)) {
		t.Fatalf("after reset, limits = %v, want %v", got, defaults)
	}

	_, inv := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "dev@x.example", "role": "developer"})
	dev := e.client()
	e.do(dev, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "developer long password"})
	if code, out := e.do(dev, "PUT", base+"/build-limits", map[string]any{"slots": 2}); code != 403 {
		t.Fatalf("developer set = %d %v, want 403", code, out)
	}
	if code, out := e.do(dev, "DELETE", base+"/build-limits", nil); code != 403 {
		t.Fatalf("developer reset = %d %v, want 403", code, out)
	}

	// What the helper last reported as its build cache is on the page, and
	// an admin can clear it; the helper does that in the background.
	if err := e.deps.Servers.SaveCacheUsed(context.Background(), id, 6<<30); err != nil {
		t.Fatal(err)
	}
	if got := builds()["cacheUsedBytes"]; got != 6*gib {
		t.Fatalf("cacheUsedBytes = %v, want 6 GiB", got)
	}
	if code, out := e.do(dev, "DELETE", base+"/build-cache", nil); code != 403 {
		t.Fatalf("developer clear = %d %v, want 403", code, out)
	}
	if code, out := e.do(c, "DELETE", base+"/build-cache", nil); code != 202 || out["clearing"] != true {
		t.Fatalf("clear = %d %v, want 202 and clearing", code, out)
	}
}

// Owners switch terminals off for a server; the server says who and when.
func TestServerAPI_Terminals(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin() // the owner
	id := e.addServer(t, ws, "apps-01", nil)
	base := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	if _, out := e.do(c, "GET", base, nil); out["terminalsOn"] != true || out["terminalsChangedBy"] != nil {
		t.Fatalf("new server = %v, want terminals on", out)
	}
	if code, out := e.do(c, "PUT", base+"/terminals", map[string]any{"on": false}); code != 200 || out["terminalsOn"] != false {
		t.Fatalf("off = %d %v", code, out)
	}
	if _, out := e.do(c, "GET", base, nil); out["terminalsOn"] != false || out["terminalsChangedBy"] != "k@example.com" || out["terminalsChangedAt"] == nil {
		t.Fatalf("after off = %v", out)
	}
	if code, out := e.do(c, "PUT", base+"/terminals", map[string]any{}); code != 422 {
		t.Fatalf("no answer = %d %v, want 422", code, out)
	}

	_, inv := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "admin@x.example", "role": "admin"})
	adm := e.client()
	e.do(adm, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "admin long password"})
	if code, out := e.do(adm, "PUT", base+"/terminals", map[string]any{"on": true}); code != 403 {
		t.Fatalf("admin set = %d %v, want 403", code, out)
	}
}

// Builds can be turned off on a server over the API; the server says it is off,
// and a server under 2 GB is suggested to turn them off (#780).
func TestServerAPI_BuildsOff(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	id := e.addServer(t, ws, "edge-01", nil) // 8 GiB of memory
	base := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	builds := func() map[string]any {
		t.Helper()
		_, out := e.do(c, "GET", base, nil)
		return out["builds"].(map[string]any)
	}
	if b := builds(); b["off"] != false || b["suggestOff"] != false {
		t.Fatalf("an 8 GB server: %v, want on and no suggestion", b)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `update servers set mem_total_bytes = 1073741824 where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if b := builds(); b["off"] != false || b["suggestOff"] != true {
		t.Fatalf("a 1 GB server: %v, want on and off suggested", b)
	}
	if code, out := e.do(c, "PUT", base+"/build-limits", map[string]any{"off": true}); code != 200 {
		t.Fatalf("turn off = %d %v", code, out)
	}
	if b := builds(); b["off"] != true || b["suggestOff"] != false {
		t.Fatalf("after turning off: %v", b)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", base+"/build-limits", map[string]any{"off": false}); code != 403 {
		t.Fatalf("developer = %d, want 403", code)
	}
}

// A server not reporting because the helper port turned its helper away
// says when and why on its page (#1138).
func TestServerAPI_SaysTheHelperWasTurnedAway(t *testing.T) {
	var refused *fleet.Refusal
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.HelperRefused = func(context.Context, uuid.UUID) *fleet.Refusal { return refused }
	})
	c, ws := e.admin()
	id := e.addServer(t, ws, "main-01", nil)
	url := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	if raw := e.raw(c, url); strings.Contains(raw, "turned") {
		t.Fatalf("a server with no refusal says it was turned away: %s", raw)
	}
	refused = &fleet.Refusal{At: time.Now(), Why: "64 connections were already open from 203.0.113.5, the most one address may have"}
	if raw := e.raw(c, url); !strings.Contains(raw, "turned its helper") || !strings.Contains(raw, "203.0.113.5") {
		t.Fatalf("server = %s, want the refusal in its status sentence", raw)
	}
}

// #1173: the refusal lookup runs on the request's context (it ends when
// the request does), not on a background one.
func TestServerAPI_RefusalLookupUsesTheRequest(t *testing.T) {
	var mu sync.Mutex
	fromRequest, asked := true, 0
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.HelperRefused = func(ctx context.Context, _ uuid.UUID) *fleet.Refusal {
			mu.Lock()
			defer mu.Unlock()
			asked++
			if ctx.Value(http.ServerContextKey) == nil {
				fromRequest = false
			}
			return nil
		}
	})
	c, ws := e.admin()
	id := e.addServer(t, ws, "main-01", nil)
	e.raw(c, "/api/v1/workspaces/"+ws+"/servers/"+id.String())
	e.raw(c, "/api/v1/workspaces/"+ws+"/servers")
	mu.Lock()
	defer mu.Unlock()
	if asked == 0 {
		t.Fatal("the refusal was never looked up")
	}
	if !fromRequest {
		t.Fatal("the refusal lookup did not run on the request's context")
	}
}

// A server's newest sample says what Stackstead itself uses there (#781).
func TestServerAPI_LatestSaysWhatStacksteadUses(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	seen := time.Now().Add(-3 * time.Second)
	id := e.addServer(t, ws, "edge-01", &seen)
	_ = metrics.Insert(context.Background(), e.deps.Pool, id, proto.Metrics{At: time.Now(), CPUPct: 42,
		Own: []proto.OwnPart{{Name: "helper", MemBytes: 40 << 20}}})
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers", nil)
	if code != 200 {
		t.Fatalf("list = %d %v", code, out)
	}
	latest := out["servers"].([]any)[0].(map[string]any)["latest"].(map[string]any)
	own, _ := latest["own"].([]any)
	if len(own) != 1 || own[0].(map[string]any)["name"] != "helper" || own[0].(map[string]any)["memBytes"] != float64(40<<20) {
		t.Fatalf("latest = %v", latest)
	}
}

// A server says whether it installs security updates by itself, from what
// its helper reported; one whose helper could not tell says nothing (#863).
func TestServerAPI_ShowsSecurityUpdates(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	id := e.addServer(t, ws, "main-01", nil)
	url := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	_, out := e.do(owner, "GET", url, nil)
	if _, ok := out["securityUpdates"]; ok {
		t.Fatalf("a helper that could not tell shows %v", out["securityUpdates"])
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `update servers set security_updates = '{"on": true, "nextAt": "2026-12-04T06:34:12Z"}' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	_, out = e.do(owner, "GET", url, nil)
	su, _ := out["securityUpdates"].(map[string]any)
	if su["on"] != true || su["nextAt"] != "2026-12-04T06:34:12Z" {
		t.Fatalf("securityUpdates = %v", out["securityUpdates"])
	}
}

// #1527 item 3: a server whose helper holds a damaged move record says so,
// in the helper's words; one whose helper says nothing shows nothing.
func TestServerAPI_ShowsADamagedMoveRecord(t *testing.T) {
	why := ""
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.HelperMoveDamaged = func(uuid.UUID) string { return why }
	})
	owner, ws := e.admin()
	id := e.addServer(t, ws, "main-01", nil)
	url := "/api/v1/workspaces/" + ws + "/servers/" + id.String()
	if _, out := e.do(owner, "GET", url, nil); out["moveDamaged"] != nil {
		t.Fatalf("a server with no damaged record shows one: %v", out["moveDamaged"])
	}
	why = "The record of a move on this server could not be read (lease.json: damaged)."
	if _, out := e.do(owner, "GET", url, nil); out["moveDamaged"] != why {
		t.Fatalf("moveDamaged = %v, want the helper's words", out["moveDamaged"])
	}
}
