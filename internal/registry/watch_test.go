// Tests for registry logins, image checks and watching, with the database
// and an in-process registry; deploys go to a recording fake.
package registry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type fixture struct {
	pool  *pgxpool.Pool
	box   *secrets.Box
	reg   *actions.Registry
	ws    uuid.UUID
	group uuid.UUID
	web   uuid.UUID
	host  string

	mu       sync.Mutex
	deployed []deploys.Request
}

var admin = actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	srv := uuid.Must(uuid.NewV7())
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name, arch) values ($1, $2, 'main-01', 'amd64')`, srv, ws.ID)
	f := &fixture{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID, host: testRegistry(t)}
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	integrations.RegisterActions(f.reg, box, integrations.Options{Registry: registry.Client{Insecure: true, AllowPrivate: true}})
	owner := admin
	owner.Role = tenancy.RoleOwner
	p := f.must(t, owner, "project.create", map[string]any{"name": "Booking"})
	e := f.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": srv})
	f.web = f.must(t, admin, "service.create", map[string]any{"environmentId": e["id"], "name": "web", "image": f.host + "/org/app", "tag": "v2.3.1"})["id"].(uuid.UUID)
	f.group = f.must(t, admin, "group.create", map[string]any{"environmentId": e["id"], "name": "booking", "imageRepo": f.host + "/org/app"})["id"].(uuid.UUID)
	f.must(t, admin, "service.set_group", map[string]any{"serviceId": f.web, "groupId": f.group})
	_, _ = pool.Exec(ctx, `update services set live_tag = 'v2.3.1', live_image = image, live_settings = settings where id = $1`, f.web)
	return f
}

func (f *fixture) must(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m, _ := out.(map[string]any)
	return m
}

func (f *fixture) watcher() *registry.Watcher {
	return &registry.Watcher{Pool: f.pool, Box: f.box, Client: registry.Client{Insecure: true, AllowPrivate: true},
		Deploy: func(_ context.Context, req deploys.Request) (uuid.UUID, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.deployed = append(f.deployed, req)
			return uuid.Nil, nil // no deployment row exists in these tests
		}}
}

func (f *fixture) lastTrigger(t *testing.T) deploys.TriggerEvent {
	t.Helper()
	list, err := deploys.Triggers(context.Background(), f.pool, f.ws, &f.group, nil, 1)
	if err != nil || len(list) == 0 {
		t.Fatalf("trigger log = %v %v", list, err)
	}
	return list[0]
}

func TestWatch_FixedTagDeploysOnDigestChange(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	push(t, f.host+"/org/app:latest", "linux/amd64")
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": f.group, "pattern": "latest"})
	w := f.watcher()
	w.CheckGroup(ctx, f.group) // the first check only notes what latest is now
	if len(f.deployed) != 0 || f.lastTrigger(t).Outcome != deploys.OutcomeNothingNew {
		t.Fatalf("first check deployed %v", f.deployed)
	}
	w.CheckGroup(ctx, f.group)
	if len(f.deployed) != 0 {
		t.Fatal("an unchanged latest was deployed")
	}
	push(t, f.host+"/org/app:latest", "linux/amd64")
	w.CheckGroup(ctx, f.group)
	if len(f.deployed) != 1 || !strings.HasPrefix(f.deployed[0].Tag, "latest@sha256:") || f.deployed[0].Trigger != deploys.TriggerRegistry || f.deployed[0].IncludeStaged {
		t.Fatalf("after a new latest, deployed = %+v", f.deployed)
	}
	if e := f.lastTrigger(t); e.Outcome != deploys.OutcomeDeployed || e.Source != "registry" {
		t.Fatalf("trigger = %+v", e)
	}
}

func TestWatch_PatternPicksHighestNewer(t *testing.T) {
	f := setup(t)
	for _, tag := range []string{"v2.3.1", "v2.4.0", "v2.10.0", "v1.9.9"} {
		push(t, f.host+"/org/app:"+tag, "linux/amd64")
	}
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": f.group, "pattern": "v2.*"})
	f.watcher().CheckGroup(context.Background(), f.group)
	if len(f.deployed) != 1 || f.deployed[0].Tag != "v2.10.0" || *f.deployed[0].GroupID != f.group {
		t.Fatalf("deployed = %+v", f.deployed)
	}
}

func TestWatch_IgnoredReasonLogged(t *testing.T) {
	f := setup(t)
	push(t, f.host+"/org/app:v3.0.0", "linux/amd64")
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": f.group, "pattern": "v2.*"})
	f.watcher().CheckGroup(context.Background(), f.group)
	if e := f.lastTrigger(t); len(f.deployed) != 0 || e.Outcome != deploys.OutcomeIgnored || e.Reason != "ignored: tag v3.0.0 does not match v2.*" {
		t.Fatalf("deployed %v, trigger %+v", f.deployed, e)
	}
}

func TestRegistryCredential_SealedAndTested(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	push(t, f.host+"/org/private:v1", "linux/amd64")
	out := f.must(t, admin, "integration.registry.add", map[string]any{"server": f.host, "username": "deploy-bot", "token": "ghp_secretvalue123", "testImage": f.host + "/org/private:v1"})
	var sealed []byte
	_ = f.pool.QueryRow(ctx, `select secret_sealed from integrations where id = $1`, out["id"]).Scan(&sealed)
	if len(sealed) == 0 || bytes.Contains(sealed, []byte("ghp_secretvalue123")) {
		t.Fatal("the registry token is not sealed")
	}
	auth, err := registry.AuthFor(ctx, f.pool, f.box, f.ws, f.host+"/org/app:v2")
	if err != nil || auth == nil || auth.Username != "deploy-bot" || auth.Password != "ghp_secretvalue123" {
		t.Fatalf("AuthFor = %+v %v", auth, err)
	}
	if auth, _ := registry.AuthFor(ctx, f.pool, f.box, f.ws, "nginx:1.27"); auth != nil {
		t.Fatal("a login for another registry was used for Docker Hub")
	}
	raw, _ := json.Marshal(map[string]any{"server": f.host, "username": "x", "token": "y", "testImage": f.host + "/org/missing:v1"})
	if _, err := f.reg.Execute(ctx, "integration.registry.add", actions.Call{Actor: admin, WorkspaceID: f.ws, Input: raw}); err == nil || !strings.Contains(err.Error(), "cannot be found") {
		t.Fatalf("a test image that does not exist = %v", err)
	}
	list, _ := integrations.List(ctx, f.pool, f.ws)
	if b, _ := json.Marshal(list); len(list) != 1 || bytes.Contains(b, []byte("ghp_")) {
		t.Fatalf("list = %s", b)
	}
}

func TestImageCheck_ProblemsForMissingAndWrongPlatform(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	push(t, f.host+"/org/app:v2", "linux/arm64")
	check := registry.ImageCheck(registry.Client{Insecure: true, AllowPrivate: true}, f.box)
	s, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	var server uuid.UUID
	_ = f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&server)
	probs := check(ctx, f.pool, deploys.Plan{Service: s, ServerID: server, Snapshot: deploys.ServiceSnapshot{Image: f.host + "/org/app", Tag: "v2"}})
	if len(probs) != 1 || !strings.Contains(probs[0].What, "built for arm64 only; this server is amd64") || probs[0].ToDo == "" {
		t.Fatalf("wrong platform = %+v", probs)
	}
	probs = check(ctx, f.pool, deploys.Plan{Service: s, ServerID: server, Snapshot: deploys.ServiceSnapshot{Image: f.host + "/org/app", Tag: "v9"}})
	if len(probs) != 1 || !strings.Contains(probs[0].What, "cannot be found") {
		t.Fatalf("missing tag = %+v", probs)
	}
	// An image built from Git is on the server, in no registry: nothing to check.
	probs = check(ctx, f.pool, deploys.Plan{Service: s, ServerID: server, Built: true, Snapshot: deploys.ServiceSnapshot{Image: "stackstead/web", Tag: "production-aaaaaaa-d0190cccc"}})
	if len(probs) != 0 {
		t.Fatalf("a built image = %+v", probs)
	}
}

// A service that builds from Git deploys on push. A new image in the
// registry must not deploy it, or its group, behind that (design 8).
func TestWatch_SkipsGitBuiltServices(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	push(t, f.host+"/org/app:v2.4.0", "linux/amd64")
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": f.group, "pattern": "v2.*"})
	if _, err := f.pool.Exec(ctx, `update services set source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"harbourpine/booking"}}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	f.watcher().CheckGroup(ctx, f.group)
	if e := f.lastTrigger(t); len(f.deployed) != 0 || e.Outcome != deploys.OutcomeIgnored || e.Reason != "ignored: web builds from Git, so it deploys on push and new images are not deployed" {
		t.Fatalf("deployed %v, trigger %+v", f.deployed, e)
	}
	// Back on its registry image, the watch deploys again.
	if _, err := f.pool.Exec(ctx, `update services set source = jsonb_set(source, '{active}', '"registry"') where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	f.watcher().CheckGroup(ctx, f.group)
	if len(f.deployed) != 1 || f.deployed[0].Tag != "v2.4.0" {
		t.Fatalf("after switching back, deployed = %+v", f.deployed)
	}
}

// A registry login can be set to take every build: its repository is
// checked when it is saved, and builds then go there under their own tags.
func TestRegistryPush_TargetFromTheLoginSetToTakeBuilds(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	target := integrations.PushTarget(f.box)
	const local = "stackstead/ad3c1518:4f677ce0-aaaaaaa-d6bac6f9"
	if p, err := target(ctx, f.pool, f.ws, local); p != nil || err != nil {
		t.Fatalf("with no registry set to take builds: %+v, %v", p, err)
	}
	raw, _ := json.Marshal(map[string]any{"server": f.host, "username": "deploy-bot", "token": "ghp_push123", "pushBuilds": true, "repository": "ghcr.io/harbourpine/stackstead"})
	if _, err := f.reg.Execute(ctx, "integration.registry.add", actions.Call{Actor: admin, WorkspaceID: f.ws, Input: raw}); err == nil || !strings.Contains(err.Error(), "on "+f.host) {
		t.Fatalf("a repository on another registry: %v", err)
	}
	f.must(t, admin, "integration.registry.add", map[string]any{"server": f.host, "username": "deploy-bot", "token": "ghp_push123", "pushBuilds": true, "repository": f.host + "/harbourpine/stackstead"})
	p, err := target(ctx, f.pool, f.ws, local)
	if err != nil || p == nil || p.Image != f.host+"/harbourpine/stackstead:ad3c1518-4f677ce0-aaaaaaa-d6bac6f9" || p.Auth.Password != "ghp_push123" || p.Auth.Username != "deploy-bot" {
		t.Fatalf("push target %+v, %v", p, err)
	}
	list, _ := integrations.List(ctx, f.pool, f.ws)
	if b, _ := json.Marshal(list); len(list) != 1 || list[0].Meta["pushBuilds"] != "true" || bytes.Contains(b, []byte("ghp_")) {
		t.Fatalf("list = %s", b)
	}
}

// A registry that accepts the connection and never answers delays only its own
// group: its check fails at the deadline with a message that says so, and
// another group's check still runs on time (#94).
func TestWatch_SlowRegistryDoesNotHoldUpOtherGroups(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env := uuid.Nil
	if err := f.pool.QueryRow(ctx, `select environment_id from deploy_groups where id = $1`, f.group).Scan(&env); err != nil {
		t.Fatal(err)
	}
	// The hanging registry: never writes a byte until the test ends.
	done := make(chan struct{})
	hang := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { <-done }))
	defer hang.Close()
	defer close(done)
	slowHost := strings.TrimPrefix(hang.URL, "http://")

	// Created first, so it is the first the loop meets.
	slow := f.must(t, admin, "group.create", map[string]any{"environmentId": env, "name": "slow", "imageRepo": slowHost + "/org/app"})["id"].(uuid.UUID)
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": slow, "pattern": "latest"})
	push(t, f.host+"/org/app:latest", "linux/amd64")
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": f.group, "pattern": "latest"})
	if _, err := f.pool.Exec(ctx, `update deploy_groups set created_at = now() - interval '1 hour' where id = $1`, slow); err != nil {
		t.Fatal(err)
	}

	w := f.watcher()
	w.CheckTimeout = 4 * time.Second
	go w.Run(ctx)

	// The good group is checked well before the slow registry's deadline.
	deadline := time.Now().Add(3 * time.Second)
	for {
		list, _ := deploys.Triggers(ctx, f.pool, f.ws, &f.group, nil, 1)
		if len(list) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the other group was not checked while a registry hung")
		}
		time.Sleep(50 * time.Millisecond)
	}
	// And the slow group's check ends with its own plain message.
	deadline = time.Now().Add(8 * time.Second)
	for {
		list, _ := deploys.Triggers(ctx, f.pool, f.ws, &slow, nil, 1)
		if len(list) > 0 {
			if e := list[0]; e.Outcome != deploys.OutcomeFailed || !strings.Contains(e.Reason, "did not answer within 4 seconds") {
				t.Fatalf("slow group trigger = %+v", e)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the slow registry's check never ended")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Watching a group whose repository is a private address logs the plain
// refusal, nothing connects to the port, and a login does not change that
// (issue 93).
func TestWatch_PrivateRepositoryRefusedInTheTriggerLog(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	hit := make(chan struct{}, 1)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			hit <- struct{}{}
			_ = c.Close()
		}
	}()
	env := uuid.Nil
	if err := f.pool.QueryRow(ctx, `select environment_id from deploy_groups where id = $1`, f.group).Scan(&env); err != nil {
		t.Fatal(err)
	}
	g := f.must(t, admin, "group.create", map[string]any{"environmentId": env, "name": "local", "imageRepo": ln.Addr().String() + "/x"})["id"].(uuid.UUID)
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": g, "pattern": "latest"})
	w := f.watcher()
	w.Client = registry.Client{Insecure: true} // production setting: private refused
	w.CheckGroup(ctx, g)
	list, _ := deploys.Triggers(ctx, f.pool, f.ws, &g, nil, 1)
	if len(list) == 0 || list[0].Outcome != deploys.OutcomeFailed ||
		list[0].Reason != "registry check failed: "+privateText {
		t.Fatalf("trigger = %+v", list)
	}
	select {
	case <-hit:
		t.Fatal("a connection reached the private address")
	case <-time.After(50 * time.Millisecond):
	}
}

// An error nobody classified goes to the server log in full and to the
// trigger log as one plain sentence, so a registry's raw answer (or an
// internal address) is not shown to tenants (issue 93).
func TestWatch_UnclassifiedErrorIsGenericInTheTriggerLog(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	odd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "internal detail 10.1.2.3 secret-ish", http.StatusInternalServerError)
	}))
	defer odd.Close()
	env := uuid.Nil
	_ = f.pool.QueryRow(ctx, `select environment_id from deploy_groups where id = $1`, f.group).Scan(&env)
	host := strings.TrimPrefix(odd.URL, "http://")
	g := f.must(t, admin, "group.create", map[string]any{"environmentId": env, "name": "odd", "imageRepo": host + "/x"})["id"].(uuid.UUID)
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": g, "pattern": "latest"})
	var logged string
	w := f.watcher()
	w.Logf = func(format string, a ...any) { logged += fmt.Sprintf(format, a...) }
	w.CheckGroup(ctx, g)
	list, _ := deploys.Triggers(ctx, f.pool, f.ws, &g, nil, 1)
	if len(list) == 0 || strings.Contains(list[0].Reason, "internal detail") || !strings.Contains(list[0].Reason, "could not read") {
		t.Fatalf("trigger = %+v", list)
	}
	if !strings.Contains(logged, "internal detail") {
		t.Fatalf("server log = %q, want the detail", logged)
	}
}

// #947: the group keeps when it last checked the registry, whatever the
// check found, so the panel can say it.
func TestWatch_LastCheckedIsKept(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	push(t, f.host+"/org/app:latest", "linux/amd64")
	f.must(t, admin, "group.set_watch", map[string]any{"groupId": f.group, "pattern": "latest"})
	g, _ := services.GetGroup(ctx, f.pool, admin, f.ws, f.group)
	if g.WatchChecked != nil {
		t.Fatalf("checked before any check: %v", g.WatchChecked)
	}
	f.watcher().CheckGroup(ctx, f.group)
	g, _ = services.GetGroup(ctx, f.pool, admin, f.ws, f.group)
	if g.WatchChecked == nil || time.Since(*g.WatchChecked) > time.Minute {
		t.Fatalf("checked = %v", g.WatchChecked)
	}
	// A failed check is a check too.
	_, _ = f.pool.Exec(ctx, `update deploy_groups set watch_checked_at = now() - interval '1 hour', image_repo = $2 where id = $1`, f.group, f.host+"/org/missing")
	f.watcher().CheckGroup(ctx, f.group)
	g, _ = services.GetGroup(ctx, f.pool, admin, f.ws, f.group)
	if g.WatchChecked == nil || time.Since(*g.WatchChecked) > time.Minute {
		t.Fatalf("checked after a failed check = %v", g.WatchChecked)
	}
}
