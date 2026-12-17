// Tests for the investigation tools about services: only what the person
// and the key may see, a service's status with its crashes, what changed,
// its settings with variable names and never values (and no names for
// viewers), its deploys, and alerts in what, why it matters, what to do form.
package investigate_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/investigate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type world struct {
	pool         *pgxpool.Pool
	box          *secrets.Box
	reg          *actions.Registry
	acts         *actions.Registry // for setting things up, when reg is swapped
	ws, server   uuid.UUID
	projA, projB uuid.UUID
	web, other   uuid.UUID // web in project A, other in project B
	dev, viewer  actions.Actor
	now          time.Time
}

var owner = actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner}

func (w *world) must(t *testing.T, name string, in any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(in)
	reg := w.reg
	if w.acts != nil {
		reg = w.acts
	}
	out, err := reg.Execute(context.Background(), name, actions.Call{Actor: owner, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m, _ := out.(map[string]any)
	return m
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	store := tenancy.NewStore(pool)
	ws, _ := store.CreateWorkspace(ctx, pool, "W")
	w := &world{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID, server: uuid.Must(uuid.NewV7()), now: time.Now()}
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'main-01', '198.51.100.9')`, w.server, w.ws)
	projects.RegisterActions(w.reg)
	services.RegisterActions(w.reg)
	variables.RegisterActions(w.reg, box)
	investigate.Register(w.reg, investigate.Deps{Pool: pool, Box: box, Now: func() time.Time { return w.now },
		Actual: func(uuid.UUID) (proto.Actual, bool) {
			return proto.Actual{Services: []proto.ActualService{{ID: w.web.String(), Containers: []proto.ContainerState{{ServiceID: w.web.String(), State: "running", Health: "healthy"}}}}}, true
		}})
	mk := func(name string) (uuid.UUID, uuid.UUID) {
		p := w.must(t, "project.create", map[string]any{"name": name})["id"].(uuid.UUID)
		e := w.must(t, "environment.create", map[string]any{"projectId": p, "name": "production", "serverId": w.server})["id"].(uuid.UUID)
		s := w.must(t, "service.create", map[string]any{"environmentId": e, "name": strings.ToLower(name) + "-web", "image": "app",
			"settings": map[string]any{"port": 3000, "replicas": 2}})["id"].(uuid.UUID)
		return p, s
	}
	w.projA, w.web = mk("A")
	w.projB, w.other = mk("B")
	person := func(email string, role tenancy.Role) actions.Actor {
		u, _ := store.CreateUser(ctx, pool, email, "x", false)
		_ = store.AddMember(ctx, pool, w.ws, u.ID, role)
		w.must(t, "member.set_projects", map[string]any{"userId": u.ID, "projectIds": []uuid.UUID{w.projA}})
		return actions.Actor{Kind: actions.ActorMCP, UserID: u.ID, Label: email, Role: role}
	}
	w.dev = person("dev@example.com", tenancy.RoleDeveloper)
	w.viewer = person("viewer@example.com", tenancy.RoleViewer)
	return w
}

func (w *world) ask(a actions.Actor, s *actions.Scope, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := w.reg.Ask(context.Background(), name, actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw, Scope: s})
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(out)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m, nil
}

var all = &actions.Scope{AllProjects: true, Logs: true}

func names(list any) []string {
	var out []string
	for _, x := range list.([]any) {
		out = append(out, x.(map[string]any)["name"].(string))
	}
	return out
}

func TestListServicesOnlyVisible(t *testing.T) {
	w := newWorld(t)
	out, err := w.ask(w.dev, all, "list_services", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(out["services"]); len(got) != 1 || got[0] != "a-web" {
		t.Fatalf("a developer limited to A sees %v", got)
	}
	out, _ = w.ask(owner, &actions.Scope{Projects: []uuid.UUID{w.projB}}, "list_services", map[string]any{})
	if got := names(out["services"]); len(got) != 1 || got[0] != "b-web" {
		t.Fatalf("an owner's key for B sees %v", got)
	}
}

func TestOtherProjectNotFound(t *testing.T) {
	w := newWorld(t)
	for _, tool := range []string{"service_status", "recent_changes", "service_settings", "list_deployments"} {
		if _, err := w.ask(w.dev, all, tool, map[string]any{"service": w.other.String()}); !errors.Is(err, projects.ErrNotFound) {
			t.Errorf("%s on another project = %v", tool, err)
		}
	}
	if _, err := w.ask(w.dev, all, "service_status", map[string]any{"service": "production/b-web"}); !errors.Is(err, projects.ErrNotFound) {
		t.Errorf("by name = %v", err)
	}
}

func TestServiceStatusCrashes(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	for i, code := range []int{137, 1} {
		// Out of memory is Docker's flag, not the exit code alone.
		_, _ = w.pool.Exec(ctx, `insert into service_deaths (service_id, server_id, at, exit_code, container, oom_killed) values ($1, $2, $3, $4, 'c1', $5)`,
			w.web, w.server, w.now.Add(-time.Duration(i+1)*time.Hour), code, code == 137)
	}
	_, _ = w.pool.Exec(ctx, `insert into service_deaths (service_id, server_id, at, exit_code, container) values ($1, $2, $3, 1, 'c1')`, w.web, w.server, w.now.Add(-48*time.Hour))
	out, err := w.ask(w.dev, all, "service_status", map[string]any{"service": "production/a-web"})
	if err != nil {
		t.Fatal(err)
	}
	crashes := out["crashesLastDay"].([]any)
	if len(crashes) != 2 || !crashes[0].(map[string]any)["outOfMemory"].(bool) || out["copiesWanted"].(float64) != 2 || out["copiesRunning"].(float64) != 1 {
		t.Fatalf("status = %v", out)
	}
}

func TestRecentChangesNewestFirst(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	for i, s := range []string{"Changed web's port", "Deployed a-web"} {
		_, _ = w.pool.Exec(ctx, `insert into activity (workspace_id, at, actor_kind, actor_label, action, target_kind, target_id, summary)
			values ($1, $2, 'person', 'o@example.com', 'x', 'service', $3, $4)`, w.ws, w.now.Add(-time.Duration(2-i)*time.Hour), w.web.String(), s)
	}
	out, err := w.ask(w.dev, all, "recent_changes", map[string]any{"service": w.web.String(), "from": w.now.Add(-24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	ch := out["changes"].([]any)
	if len(ch) < 2 || !strings.Contains(ch[0].(map[string]any)["untrusted_what"].(string), "Deployed") {
		t.Fatalf("changes = %v", ch)
	}
}

func (w *world) secretVar(t *testing.T) {
	t.Helper()
	var env uuid.UUID
	_ = w.pool.QueryRow(context.Background(), `select environment_id from services where id = $1`, w.web).Scan(&env)
	w.must(t, "variable.set", map[string]any{"environmentId": env, "serviceId": w.web, "name": "STRIPE_KEY", "value": "sk_live_SECRET", "secret": true})
	w.must(t, "variable.set", map[string]any{"environmentId": env, "serviceId": w.web, "name": "NODE_ENV", "value": "plain-mode-xyz"})
}

func TestSettingsNamesNoValues(t *testing.T) {
	w := newWorld(t)
	w.secretVar(t)
	out, err := w.ask(w.dev, all, "service_settings", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "sk_live_SECRET") || strings.Contains(string(raw), "plain-mode-xyz") || !strings.Contains(string(raw), "STRIPE_KEY") {
		t.Fatalf("settings = %s", raw)
	}
	if out["port"].(float64) != 3000 {
		t.Fatalf("port = %v", out["port"])
	}
}

func TestViewerSeesNoVariableNames(t *testing.T) {
	w := newWorld(t)
	w.secretVar(t)
	for _, tool := range []string{"service_settings", "recent_changes"} {
		out, err := w.ask(w.viewer, &actions.Scope{AllProjects: true}, tool, map[string]any{"service": w.web.String()})
		if err != nil {
			t.Fatal(err)
		}
		if raw, _ := json.Marshal(out); strings.Contains(string(raw), "STRIPE_KEY") || strings.Contains(string(raw), "NODE_ENV") {
			t.Fatalf("a viewer sees variable names in %s: %s", tool, raw)
		}
	}
}

func TestListAlertsWhatMattersTodo(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo)
		values ($1, $2, 'stopped', 'service', $3, 'a-web', 'outage', $4, 'Stopped: a-web', 'a-web stopped.', 'Visitors see errors.', 'Open its logs.')`,
		uuid.New(), w.ws, w.web, w.now.Add(-time.Hour))
	_, _ = w.pool.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo)
		values ($1, $2, 'stopped', 'service', $3, 'b-web', 'outage', $4, 'Stopped: b-web', 'b-web stopped.', 'x', 'y')`,
		uuid.New(), w.ws, w.other, w.now.Add(-time.Hour))
	out, err := w.ask(w.dev, all, "list_alerts", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	list := out["alerts"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["untrusted_todo"] != "Open its logs." {
		t.Fatalf("alerts = %v", list)
	}
}

// The start command and the health check command are cleaned: an app's
// command line can carry a secret (mid-review I6).
func TestSettingsCommandsCleaned(t *testing.T) {
	w := newWorld(t)
	w.secretVar(t)
	_, err := w.pool.Exec(context.Background(), `update services set settings = settings
		|| jsonb_build_object('command', jsonb_build_array('node', 'app.js', '--stripe=sk_live_SECRET', '--db-password=hunter2xyz'))
		|| jsonb_build_object('health', jsonb_build_object('kind', 'exec', 'command', jsonb_build_array('sh', '-c', 'curl -H "Authorization: Bearer abcdefghij123" localhost')))
		where id = $1`, w.web)
	if err != nil {
		t.Fatal(err)
	}
	out, err := w.ask(w.dev, all, "service_settings", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	for _, leak := range []string{"sk_live_SECRET", "hunter2xyz", "abcdefghij123"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("settings show %q: %s", leak, raw)
		}
	}
	if !strings.Contains(string(raw), "app.js") {
		t.Fatalf("the command is gone: %s", raw)
	}
}

// recent_changes also shows what is recorded against the service's
// deploys, variables and domains, not only against the service itself
// (mid-review I4). A viewer sees no variable names, including in a
// required-variables change (mid-review #15).
func TestRecentChangesAroundTheService(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.secretVar(t) // variable.set rows, recorded against each variable
	var env uuid.UUID
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.web).Scan(&env)
	dep, err := deploys.Create(ctx, w.pool, deploys.Deployment{WorkspaceID: w.ws, EnvironmentID: env, ServiceID: &w.web, ServiceIDs: []uuid.UUID{w.web},
		Trigger: deploys.TriggerDashboard})
	if err != nil {
		t.Fatal(err)
	}
	dom := uuid.Must(uuid.NewV7())
	_, _ = w.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'shop.example.com')`, dom, w.ws, w.web)
	for _, r := range [][3]string{
		{"deployment", dep.String(), "Started a deploy of a-web"},
		{"domain", dom.String(), "Added shop.example.com to a-web."},
		{"service", w.web.String(), "Required STRIPE_KEY before a deploy"},
	} {
		action := "x." + r[0]
		if r[0] == "service" {
			action = "service.set_required_vars"
		}
		if _, err := w.pool.Exec(ctx, `insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary)
			values ($1, 'person', 'o@example.com', $2, $3, $4, $5)`, w.ws, action, r[0], r[1], r[2]); err != nil {
			t.Fatal(err)
		}
	}
	// The rows carry the database's clock; put them inside the world's day.
	_, _ = w.pool.Exec(ctx, `update activity set at = $1 where workspace_id = $2`, w.now.Add(-time.Minute), w.ws)
	out, err := w.ask(w.dev, all, "recent_changes", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	for _, want := range []string{"Started a deploy of a-web", "shop.example.com", "STRIPE_KEY"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("recent changes miss %q: %s", want, raw)
		}
	}
	out, err = w.ask(w.viewer, &actions.Scope{AllProjects: true}, "recent_changes", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "STRIPE_KEY") || !strings.Contains(string(raw), "shop.example.com") {
		t.Fatalf("a viewer's recent changes: %s", raw)
	}
}

func TestListAlertsCauseIsUntrusted(t *testing.T) {
	w := newWorld(t)
	_, _ = w.pool.Exec(context.Background(), `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo,
		cause_strength, cause_text) values ($1, $2, 'stopped', 'service', $3, 'a-web', 'outage', $4, 'Stopped: a-web', 'x', 'y', 'z', 'likely', 'Began 4 minutes after Adaeze: Deployed a-web')`,
		uuid.New(), w.ws, w.web, w.now.Add(-time.Hour))
	out, err := w.ask(w.dev, all, "list_alerts", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	a := out["alerts"].([]any)[0].(map[string]any)
	if a["cause_strength"] != "likely" || a["untrusted_cause"] != "Began 4 minutes after Adaeze: Deployed a-web" || a["cause"] != nil {
		t.Fatalf("alert = %v", a)
	}
}

// A grouped backup alert names the apps it holds: a person who sees only app A
// reads only A, and an ended group names none (#1951).
func TestListAlertsGroupNamesOnlyVisibleApps(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	storage := uuid.New()
	if _, err := w.pool.Exec(ctx, `insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed)
		values ($1, $2, 'B2', 'e', 'b', 'k', '\x00')`, storage, w.ws); err != nil {
		t.Fatal(err)
	}
	reason := "Skipped: the server was busy or offline for over 2 hours, so this backup did not start."
	for _, svc := range []uuid.UUID{w.web, w.other} {
		if _, err := w.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, reason, queued_at, finished_at)
			values ($1, $2, $3, $4, $5, 'volumes', 'skipped', $6, $7, $7)`, uuid.New(), w.ws, svc, storage, w.server, reason, w.now); err != nil {
			t.Fatal(err)
		}
	}
	id := uuid.New()
	if _, err := w.pool.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo, detail, server_id)
		values ($1, $2, 'backup-group', 'server', $3, 'main-01', 'action', $4, 'Backups skipped on main-01: 2 apps (2 parts)', 'main-01 skipped backups for A (a-web), B (b-web).', 'x', 'y', $5, $6)`,
		id, w.ws, uuid.New(), w.now.Add(-time.Hour), reason, w.server); err != nil {
		t.Fatal(err)
	}
	read := func(actor actions.Actor, in map[string]any) map[string]any {
		out, err := w.ask(actor, all, "list_alerts", in)
		if err != nil {
			t.Fatal(err)
		}
		list := out["alerts"].([]any)
		if len(list) != 1 {
			t.Fatalf("alerts = %v", list)
		}
		return list[0].(map[string]any)
	}
	got := read(w.dev, map[string]any{})
	what, title := got["untrusted_what"].(string), got["title"].(string)
	if !strings.Contains(what, "A (") || strings.Contains(what, "B (") || strings.Contains(what, "b-web") || !strings.Contains(title, "1 app (1 part)") {
		t.Fatalf("title %q, what %q; want only app A named", title, what)
	}
	if owned := read(owner, map[string]any{}); !strings.Contains(owned["untrusted_what"].(string), "B (") {
		t.Fatalf("what = %q; someone who sees every app reads them all", owned["untrusted_what"])
	}
	if _, err := w.pool.Exec(ctx, `update alerts set state = 'resolved', resolved_at = $2 where id = $1`, id, w.now); err != nil {
		t.Fatal(err)
	}
	got = read(w.dev, map[string]any{"ended": true})
	if what := got["untrusted_what"].(string); strings.Contains(what, "A (") || strings.Contains(what, "a-web") || strings.Contains(got["title"].(string), "app") {
		t.Fatalf("title %q, what %q; an ended group names no app", got["title"], what)
	}
}
