// Tests for staged changes, deployment records, the trigger log and
// scheduled job runs.
package deploys_test

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type fixture struct {
	pool    *pgxpool.Pool
	box     *secrets.Box
	reg     *actions.Registry
	ws, env uuid.UUID
	web     uuid.UUID
}

var dev = actions.Actor{Kind: actions.ActorPerson, Label: "dev@example.com", Role: tenancy.RoleDeveloper}

func setup(t *testing.T) *fixture {
	t.Helper()
	return setupOn(t, dbtest.New(t))
}

// setupOn is setup on a pool the test made itself.
func setupOn(t *testing.T, pool *pgxpool.Pool) *fixture {
	t.Helper()
	ctx := context.Background()
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	srv := uuid.Must(uuid.NewV7())
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, srv, ws.ID)
	f := &fixture{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID}
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	variables.RegisterActions(f.reg, box)
	deploys.RegisterActions(f.reg, box)
	owner := dev
	owner.Role = tenancy.RoleOwner
	p := f.must(t, owner, "project.create", map[string]any{"name": "Booking"})
	e := f.must(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": srv})
	f.env = e["id"].(uuid.UUID)
	f.web = f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "web", "image": "ghcr.io/org/web", "tag": "v1", "settings": map[string]any{"port": 3000}})["id"].(uuid.UUID)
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

// deployAll pretends the first deploy succeeded: whatever is staged is live.
func (f *fixture) deployAll(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	snap, err := deploys.Snapshot(ctx, f.pool, f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := f.pool.Begin(ctx)
	if err := deploys.ApplyStaged(ctx, tx, f.ws, f.env, map[uuid.UUID]deploys.ServiceSnapshot{f.web: snap}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
}

func (f *fixture) pending(t *testing.T) []deploys.StagedChange {
	t.Helper()
	p, err := deploys.Pending(context.Background(), f.pool, f.box, f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStaged_VariableChangeIsStagedNotLive(t *testing.T) {
	f := setup(t)
	f.deployAll(t)
	if p := f.pending(t); len(p) != 0 {
		t.Fatalf("after deploying, pending = %+v", p)
	}
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "MODE", "value": "fast"})
	p := f.pending(t)
	if len(p) != 1 || p[0].Kind != deploys.KindVariable || p[0].Target != "MODE" || p[0].After != "fast" || p[0].ServiceName != "web" {
		t.Fatalf("pending = %+v", p)
	}
	live, _ := variables.Resolve(context.Background(), f.pool, f.box, f.ws, f.web, nil, variables.Live)
	if _, ok := live.Env["MODE"]; ok {
		t.Fatal("a staged variable is already live")
	}
}

func TestStaged_SettingsAndImageChangesListed(t *testing.T) {
	f := setup(t)
	f.deployAll(t)
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "tag": "v2", "settings": map[string]any{"port": 8080, "replicas": 2}})
	got := map[string]deploys.StagedChange{}
	for _, c := range f.pending(t) {
		got[c.Target] = c
	}
	if c := got["tag"]; c.Kind != deploys.KindImage || c.Before != "v1" || c.After != "v2" {
		t.Fatalf("tag change = %+v (all %v)", c, got)
	}
	if c := got["port"]; c.Kind != deploys.KindSettings || c.Before != "3000" || c.After != "8080" {
		t.Fatalf("port change = %+v", c)
	}
	if c := got["replicas"]; c.Before != "1" || c.After != "2" {
		t.Fatalf("replicas change = %+v", c)
	}
}

func TestStaged_DiscardDropsOnlyChosen(t *testing.T) {
	f := setup(t)
	f.deployAll(t)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "A", "value": "1"})
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "settings": map[string]any{"port": 8080}})
	var portID string
	for _, c := range f.pending(t) {
		if c.Target == "port" {
			portID = c.ID
		}
	}
	f.must(t, dev, "staged.discard", map[string]any{"environmentId": f.env, "ids": []string{portID}})
	p := f.pending(t)
	if len(p) != 1 || p[0].Target != "A" {
		t.Fatalf("after discarding the port change, pending = %+v", p)
	}
	s, _ := services.Get(context.Background(), f.pool, dev, f.ws, f.web)
	if s.Settings.Port != 3000 {
		t.Fatalf("port = %d, want 3000 back", s.Settings.Port)
	}
	f.must(t, dev, "staged.discard", map[string]any{"environmentId": f.env})
	if p := f.pending(t); len(p) != 0 {
		t.Fatalf("after discarding all, pending = %+v", p)
	}
}

// A service that has never been deployed is one staged change, "added": its
// own variables (a new database's password, say) are part of it, and
// discarding everything never drops them.
func TestStaged_NewServiceIsOneChangeWithItsVariables(t *testing.T) {
	f := setup(t)
	f.deployAll(t)
	db := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "db", "image": "postgres", "tag": "18"})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": db, "name": "POSTGRES_PASSWORD", "value": "s3cret", "secret": true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "SHARED", "value": "1"})
	p := f.pending(t)
	if len(p) != 2 {
		t.Fatalf("pending = %+v, want the new service and the shared variable", p)
	}
	for _, c := range p {
		if c.Target == "POSTGRES_PASSWORD" {
			t.Fatalf("a new service's own variable is listed on its own: %+v", c)
		}
	}
	f.must(t, dev, "staged.discard", map[string]any{"environmentId": f.env})
	if p := f.pending(t); len(p) != 1 || p[0].Change != "added" {
		t.Fatalf("after discarding all, pending = %+v, want only the new service", p)
	}
	next, err := variables.Resolve(context.Background(), f.pool, f.box, f.ws, db, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := next.Env["POSTGRES_PASSWORD"]; !ok {
		t.Fatal("discarding everything dropped the new service's own password")
	}
}

func TestSnapshot_HasNoSecretValues(t *testing.T) {
	f := setup(t)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "STRIPE_KEY", "value": "sk_live_snapshot_secret", "secret": true})
	snap, err := deploys.Snapshot(context.Background(), f.pool, f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(snap)
	if strings.Contains(string(b), "sk_live_snapshot_secret") || !strings.Contains(string(b), "STRIPE_KEY") || snap.Tag != "v1" {
		t.Fatalf("snapshot = %s", b)
	}
}

func TestApplyStaged_ChangeMadeDuringDeployStaysStaged(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "MODE", "value": "one"})
	snap, _ := deploys.Snapshot(ctx, f.pool, f.ws, f.web)
	// While the deploy runs, someone stages another change.
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "MODE", "value": "two"})
	tx, _ := f.pool.Begin(ctx)
	if err := deploys.ApplyStaged(ctx, tx, f.ws, f.env, map[uuid.UUID]deploys.ServiceSnapshot{f.web: snap}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	if p := f.pending(t); len(p) != 1 || p[0].After != "two" {
		t.Fatalf("pending = %+v, want the change made during the deploy", p)
	}
}

func TestTriggerLog_KeepsLast500(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for i := range 510 {
		if err := deploys.LogTrigger(ctx, f.pool, deploys.TriggerEvent{WorkspaceID: f.ws, ServiceID: &f.web, Source: "ci", Outcome: deploys.OutcomeNothingNew,
			Reason: "check " + string(rune('a'+i%26))}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := deploys.Triggers(ctx, f.pool, f.ws, nil, &f.web, 1000)
	if err != nil || len(list) != deploys.TriggerKeep {
		t.Fatalf("kept %d, %v, want %d", len(list), err, deploys.TriggerKeep)
	}
}

func TestJobRuns_KeepsLast100(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	now := time.Now()
	for i := range 105 {
		run := proto.JobRun{ServiceID: f.web.String(), StartedAt: now.Add(time.Duration(i) * time.Minute), FinishedAt: now.Add(time.Duration(i)*time.Minute + time.Second), ExitCode: 0, Outcome: proto.RunSucceeded, Output: "ok"}
		if err := deploys.RecordRun(ctx, f.pool, f.ws, run); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := deploys.Runs(ctx, f.pool, f.ws, f.web, 1000)
	if err != nil || len(runs) != deploys.RunsKeep || !runs[0].StartedAt.After(runs[1].StartedAt) {
		t.Fatalf("runs = %d %v", len(runs), err)
	}
}

func TestDeploymentLog_CappedHeadAndTail(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id, err := deploys.Create(ctx, f.pool, deploys.Deployment{WorkspaceID: f.ws, EnvironmentID: f.env, ServiceID: &f.web, Trigger: deploys.TriggerDashboard, Tag: "v1", StartedBy: "dev@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("x", 1023) + "\n"
	if err := deploys.AppendLog(ctx, f.pool, f.ws, id, "FIRST LINE\n"); err != nil {
		t.Fatal(err)
	}
	for range 1500 {
		if err := deploys.AppendLog(ctx, f.pool, f.ws, id, line); err != nil {
			t.Fatal(err)
		}
	}
	if err := deploys.AppendLog(ctx, f.pool, f.ws, id, "LAST LINE\n"); err != nil {
		t.Fatal(err)
	}
	d, err := deploys.Get(ctx, f.pool, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Log) > deploys.LogMax+200 || !strings.HasPrefix(d.Log, "FIRST LINE") || !strings.HasSuffix(d.Log, "LAST LINE\n") || !strings.Contains(d.Log, "lines left out") {
		t.Fatalf("log is %d bytes; starts %q ends %q", len(d.Log), d.Log[:20], d.Log[len(d.Log)-20:])
	}
}

// #1060: Undo on a variable of a part that was never deployed removes it,
// and says one was dropped; Undo all still keeps the part's own set-up.
func TestStaged_UndoNewPartVariableRemovesIt(t *testing.T) {
	f := setup(t)
	f.deployAll(t)
	ctx := context.Background()
	db := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "api", "image": "ghcr.io/org/api", "tag": "v1"})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": db, "name": "DATABASE_URL", "value": "postgresql://localhost/dev"})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": db, "name": "KEEP", "value": "1"})
	var id uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from variables where service_id = $1 and name = 'DATABASE_URL'`, db).Scan(&id); err != nil {
		t.Fatal(err)
	}
	out := f.must(t, dev, "staged.discard", map[string]any{"environmentId": f.env, "ids": []string{id.String()}})
	if out["discarded"] != 1 {
		t.Fatalf("discarded = %v, want 1", out["discarded"])
	}
	var left []string
	rows, _ := f.pool.Query(ctx, `select name from variables where service_id = $1 order by name`, db)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		left = append(left, n)
	}
	rows.Close()
	if len(left) != 1 || left[0] != "KEEP" {
		t.Fatalf("variables left = %v, want only KEEP", left)
	}
	f.must(t, dev, "staged.discard", map[string]any{"environmentId": f.env})
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from variables where service_id = $1`, db).Scan(&n)
	if n != 1 {
		t.Fatalf("Undo all dropped a new part's own variables: %d left", n)
	}
}

// #925: lines said at once, as a build's steps while the deploy says other
// things, are all kept.
func TestDeploymentLog_AppendsAtOnceKeepEveryLine(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id, err := deploys.Create(ctx, f.pool, deploys.Deployment{WorkspaceID: f.ws, EnvironmentID: f.env, ServiceID: &f.web, Trigger: deploys.TriggerDashboard, Tag: "v1", StartedBy: "dev@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			if err := deploys.AppendLog(ctx, f.pool, f.ws, id, fmt.Sprintf("line %d\n", i)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	d, _ := deploys.Get(ctx, f.pool, f.ws, id)
	if n := strings.Count(d.Log, "\n"); n != 40 {
		t.Fatalf("kept %d of 40 lines", n)
	}
}

// A part built from code has no registry image of its own: after a deploy
// from Git, the image it built is live, and nothing is waiting. Comparing
// the empty registry image with the built one listed "Image → :" as a
// change after every push, and deploying it built again for nothing.
func TestStaged_BuiltFromGitLeavesNoImageChange(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set image = '', tag = '', source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"harbourpine/booking","branch":"main"}}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	f.deployAll(t)
	// What a Git deploy's makeLive records: the built image, not the registry's.
	if _, err := f.pool.Exec(ctx, `update services set live_image = 'stackstead/268885cb', live_tag = '463f27b4-09b93d5-df886d4d5' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if p := f.pending(t); len(p) != 0 {
		t.Fatalf("after a deploy from Git, pending = %+v; want nothing", p)
	}
	// Undo all leaves the registry fields alone too: they are not a change,
	// and copying the built image into them would make "switch to registry"
	// take a locally built name for a registry's.
	if _, err := deploys.Discard(ctx, f.pool, f.ws, f.env, nil); err != nil {
		t.Fatal(err)
	}
	var image, tag string
	if err := f.pool.QueryRow(ctx, `select image, tag from services where id = $1`, f.web).Scan(&image, &tag); err != nil {
		t.Fatal(err)
	}
	if image != "" || tag != "" {
		t.Fatalf("Undo all set the registry image to %q:%q; want it left empty", image, tag)
	}
	// Moving the part back to a registry image is a change, as before.
	if _, err := f.pool.Exec(ctx, `update services set image = 'ghcr.io/org/web', tag = 'v2', source = source || '{"active":"registry"}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if p := f.pending(t); len(p) != 1 || p[0].Kind != deploys.KindImage || p[0].After != "ghcr.io/org/web:v2" {
		t.Fatalf("after moving to a registry image, pending = %+v", p)
	}
}

// #1752: a part deployed from Git, switched to a registry image and then
// undone builds from Git again. Undo all used to copy the image it built
// into its registry settings, while it still took its image from the
// registry, so its next deploy pulled a name only this server has.
func TestStaged_UndoASwitchToTheRegistryBuildsFromGitAgain(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set image = '', tag = '', source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"harbourpine/booking","branch":"main"}}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	f.deployAll(t)
	if _, err := f.pool.Exec(ctx, `update services set live_image = 'stackstead/268885cb', live_tag = '463f27b4-09b93d5-df886d4d5' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	// What switching to a registry image does.
	if _, err := f.pool.Exec(ctx, `update services set image = 'ghcr.io/org/web', tag = 'v2', source = source || '{"active":"registry"}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if p := f.pending(t); len(p) != 1 || p[0].Kind != deploys.KindImage {
		t.Fatalf("the switch is not waiting: %+v", p)
	}
	if _, err := deploys.Discard(ctx, f.pool, f.ws, f.env, nil); err != nil {
		t.Fatal(err)
	}
	var active, image, tag string
	if err := f.pool.QueryRow(ctx, `select source->>'active', image, tag from services where id = $1`, f.web).Scan(&active, &image, &tag); err != nil {
		t.Fatal(err)
	}
	if active != "git" {
		t.Fatalf("after Undo all the part takes its image from %q; want it to build from Git again", active)
	}
	if strings.HasPrefix(image, "stackstead/") {
		t.Fatalf("Undo all wrote the built image %s:%s into the registry settings", image, tag)
	}
	if p := f.pending(t); len(p) != 0 {
		t.Fatalf("after Undo all, pending = %+v", p)
	}
}

// onGitHubFixture is a part of an app that builds on GitHub and has not
// deployed from GitHub yet: it still runs the image built on the server.
func onGitHubFixture(t *testing.T) *fixture {
	t.Helper()
	f := setup(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set image = '', tag = '', source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"harbourpine/booking","branch":"main"}}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	f.deployAll(t)
	if _, err := f.pool.Exec(ctx, `update services set live_image = 'stackstead/268885cb', live_tag = '463f27b4-09b93d5-df886d4d5' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	// What moving the app to GitHub does to the part.
	if _, err := f.pool.Exec(ctx, `update services set image = 'ghcr.io/org/web', tag = 'main', source = '{"active":"registry","beforeGitHub":{"image":"","tag":""},"git":{"installationId":42,"repoId":7,"fullName":"harbourpine/booking","branch":"main"}}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update projects set build_where = 'github' where production_env_id = $1`, f.env); err != nil {
		t.Fatal(err)
	}
	return f
}

// #1956: while the app builds on GitHub its part pulls the image the workflow
// pushed, so its image differs from the one it runs. Undo must not take the
// part back to building on the server: a push would then build it here and
// the workflow would build it again.
func TestStaged_UndoWhileTheAppBuildsOnGitHubKeepsTheGitHubImage(t *testing.T) {
	f := onGitHubFixture(t)
	ctx := context.Background()
	if _, err := deploys.Discard(ctx, f.pool, f.ws, f.env, nil); err != nil {
		t.Fatal(err)
	}
	var active, image string
	if err := f.pool.QueryRow(ctx, `select source->>'active', image from services where id = $1`, f.web).Scan(&active, &image); err != nil {
		t.Fatal(err)
	}
	if active != "registry" || image != "ghcr.io/org/web" {
		t.Fatalf("Undo changed a part of an app that builds on GitHub: source %q, image %q", active, image)
	}
}

// #1956: that change is not offered for undoing, and says why.
func TestStaged_TheSwitchToGitHubIsNotOfferedForUndo(t *testing.T) {
	f := onGitHubFixture(t)
	p := f.pending(t)
	if len(p) != 1 || p[0].Kind != deploys.KindImage || p[0].Locked == "" {
		t.Fatalf("pending = %+v, want one image change with a reason it stays", p)
	}
}

// #1968: a part that ran an image picked from a registry when its app moved
// to GitHub is switching too, until GitHub's image runs: its switch is locked.
func TestStaged_ASwitchFromAPickedRegistryImageIsLockedToo(t *testing.T) {
	f := onGitHubFixture(t)
	if _, err := f.pool.Exec(context.Background(), `update services set live_image = 'docker.io/acme/web', live_tag = '1.2' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	p := f.pending(t)
	if len(p) != 1 || p[0].Kind != deploys.KindImage || p[0].Locked == "" {
		t.Fatalf("pending = %+v, want the switch to GitHub locked", p)
	}
}

// #1956: once the part has deployed from GitHub, a tag staged by hand is an
// ordinary change and Undo restores it.
func TestStaged_ATagEditedAfterAGitHubDeployCanBeUndone(t *testing.T) {
	f := onGitHubFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set live_image = 'ghcr.io/org/web', live_tag = 'abc123@sha256:aa', tag = 'abc123@sha256:aa' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update services set tag = 'v9' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	p := f.pending(t)
	if len(p) != 1 || p[0].Kind != deploys.KindImage || p[0].Locked != "" {
		t.Fatalf("pending = %+v, want one image change that can be undone", p)
	}
	if n, err := deploys.Discard(ctx, f.pool, f.ws, f.env, nil); err != nil || n != 1 {
		t.Fatalf("Discard = %d, %v", n, err)
	}
	var tag string
	if err := f.pool.QueryRow(ctx, `select tag from services where id = $1`, f.web).Scan(&tag); err != nil || tag != "abc123@sha256:aa" {
		t.Fatalf("tag = %q, %v", tag, err)
	}
}

// An environment that is not there is not an error to Discard.
func TestStaged_UndoOfAnUnknownEnvironmentChangesNothing(t *testing.T) {
	f := setup(t)
	if n, err := deploys.Discard(context.Background(), f.pool, f.ws, uuid.New(), nil); err != nil || n != 0 {
		t.Fatalf("Discard = %d, %v", n, err)
	}
}
