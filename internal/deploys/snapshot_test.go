// Tests for the snapshot before a release step: taken of each linked
// PostgreSQL database (never Redis) only when the deploy has a release
// step, a big database asks to continue or cancel, and a restore stops the
// linked apps, says how it went and can roll the app back.
package deploys_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// withDatabases adds orders-db (PostgreSQL) and cache (Redis), both linked to web.
func (f *fixture) withDatabases(t *testing.T) (pg, redis uuid.UUID) {
	t.Helper()
	databases.RegisterActions(f.reg, f.box)
	pg = f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "orders-db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	redis = f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "cache", "engine": "redis", "version": "8"})["id"].(uuid.UUID)
	for _, d := range []uuid.UUID{pg, redis} {
		f.must(t, dev, "database.link", map[string]any{"databaseId": d, "serviceIds": []uuid.UUID{f.web}})
	}
	return pg, redis
}

// wasDeployed marks a database as deployed before, so it holds data: a
// database never deployed has no snapshot (#1195).
func (f *fixture) wasDeployed(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) state(t *testing.T, id uuid.UUID) deploys.Deployment {
	t.Helper()
	d, err := deploys.Get(context.Background(), f.pool, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPipeline_SnapshotOnlyWithReleaseStepAndPostgres(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	pg, _ := f.withDatabases(t)

	// No release step: no snapshot.
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s: %s", d.Status, d.Reason)
	}
	if n := h.count(proto.JobSnapshot); n != 0 {
		t.Fatalf("%d snapshots without a release step", n)
	}

	// With one: PostgreSQL only, right before the release step.
	g := f.group(t, []string{"php", "artisan", "migrate"}, f.web)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	snaps := h.jobsOf(proto.JobSnapshot)
	if len(snaps) != 1 || snaps[0].Service.ID != pg.String() || snaps[0].Snapshot.DeploymentID != d.ID.String() || snaps[0].Snapshot.Keep != 3 || snaps[0].Snapshot.MaxBytes != 10<<30 {
		t.Fatalf("snapshot jobs %+v", snaps)
	}
	kinds := h.kinds()
	if s, r := slices.Index(kinds, "snapshot"), slices.Index(kinds, "release"); s < 0 || r < s {
		t.Fatalf("steps %v: the snapshot comes before the release step", kinds)
	}
	if st, _ := e.Steps().State(context.Background(), d.ID, "snapshot:"+pg.String()); st != deploys.StepSucceeded {
		t.Fatalf("snapshot step = %s", st)
	}
	list, err := databases.SnapshotsOf(context.Background(), f.pool, f.ws, pg)
	if err != nil || len(list) != 1 || list[0].DeploymentID == nil || *list[0].DeploymentID != d.ID || list[0].SHA256 == "" {
		t.Fatalf("snapshots %+v, %v", list, err)
	}
}

func TestPipeline_BigDatabaseAsksContinueOrCancel(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	pg, _ := f.withDatabases(t)
	f.wasDeployed(t, pg)
	g := f.group(t, []string{"migrate"}, f.web)
	h.mu.Lock()
	h.dbBytes = 12 << 30
	h.mu.Unlock()
	ctx := context.Background()

	id, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true, Actor: dev})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the deploy to ask", func() bool { return f.state(t, id).Status == deploys.StatusWaiting })
	if d := f.state(t, id); !strings.Contains(d.Reason, "12.0 GB") || !strings.Contains(d.Reason, "Continue without a snapshot, or cancel") {
		t.Fatalf("question %q", d.Reason)
	}
	if h.count(proto.JobRelease) != 0 {
		t.Fatal("the release step ran while the deploy waited")
	}
	raw := map[string]any{"deploymentId": id, "choice": "retry"}
	if err := f.try(dev, "deploy.snapshot_choice", raw); err == nil {
		t.Fatal("a choice that was not offered was taken")
	}
	f.must(t, dev, "deploy.snapshot_choice", map[string]any{"deploymentId": id, "choice": "continue"})
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, _ := e.Wait(wctx, id)
	if d.Status != deploys.StatusSucceeded || h.count(proto.JobRelease) != 1 {
		t.Fatalf("after continue = %s (%d release steps): %s", d.Status, h.count(proto.JobRelease), d.Reason)
	}
	if st, _ := e.Steps().State(ctx, id, "snapshot:"+pg.String()); st != deploys.StepSkipped {
		t.Fatalf("snapshot step = %s, want skipped", st)
	}

	id, _ = e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true, Actor: dev})
	eventually(t, "the second deploy to ask", func() bool { return f.state(t, id).Status == deploys.StatusWaiting })
	f.must(t, dev, "deploy.snapshot_choice", map[string]any{"deploymentId": id, "choice": "cancel"})
	if d, _ := e.Wait(wctx, id); d.Status != deploys.StatusCancelled || h.count(proto.JobRelease) != 1 {
		t.Fatalf("after cancel = %s (%d release steps)", d.Status, h.count(proto.JobRelease))
	}
}

func TestRestore_StopsAppsAndOffersRollback(t *testing.T) {
	inZone(t, time.FixedZone("WAT", 3600)) // the database hands times back in the server's zone (#1806)
	f := setup(t)
	e, h := newEngine(t, f)
	pg, _ := f.withDatabases(t)
	g := f.group(t, []string{"migrate"}, f.web)
	ctx := context.Background()
	for _, tag := range []string{"v1", "v2"} {
		if d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: tag, Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
			t.Fatalf("deploy %s = %s", tag, d.Status)
		}
	}
	list, _ := databases.SnapshotsOf(ctx, f.pool, f.ws, pg)
	snap := list[0] // taken before v2's release step
	in := map[string]any{"snapshotId": snap.ID, "confirm": "orders-db", "rollbackApp": true}
	if err := f.try(dev, "database.restore_snapshot", in); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer restoring: %v", err)
	}
	if err := f.try(owner, "database.restore_snapshot", map[string]any{"snapshotId": snap.ID, "confirm": "orders"}); err == nil || !strings.Contains(err.Error(), "orders-db") {
		t.Fatalf("without the database's name: %v", err)
	}

	// What the helper says about the tables' owners goes with it (#1268).
	h.mu.Lock()
	h.detail = map[proto.JobKind]string{proto.JobRestore: "Made without a login, as none was found to copy: reporter."}
	h.mu.Unlock()
	f.must(t, owner, "database.restore_snapshot", in)
	eventually(t, "the restore and the rollback", func() bool { return f.svc(t).LiveTag == "v1" })
	r := h.jobsOf(proto.JobRestore)
	if len(r) != 1 || r[0].Service.ID != pg.String() || r[0].Restore.Path != snap.Path || r[0].Restore.SHA256 != snap.SHA256 ||
		len(r[0].Restore.Apps) != 1 || r[0].Restore.Apps[0].ID != f.web.String() {
		t.Fatalf("restore jobs %+v", r)
	}
	eventually(t, "Activity to say so", func() bool {
		var n int
		_ = f.pool.QueryRow(ctx, `select count(*) from activity where summary = $1`,
			"Restored orders-db to the snapshot taken "+snap.TakenAt.UTC().Format("2 Jan 15:04")+" UTC. Made without a login, as none was found to copy: reporter.").Scan(&n)
		return n == 1
	})

	// A failed restore changes nothing, says so, and rolls nothing back.
	h.mu.Lock()
	h.fail[proto.JobRestore] = "The restore failed, so nothing changed: pg_restore: error: could not read input file"
	h.mu.Unlock()
	var before int
	_ = f.pool.QueryRow(ctx, `select count(*) from deployments`).Scan(&before)
	f.must(t, owner, "database.restore_snapshot", in)
	eventually(t, "Activity to say the restore failed", func() bool {
		var n int
		_ = f.pool.QueryRow(ctx, `select count(*) from activity where summary like 'The restore of orders-db failed, so nothing changed%'`).Scan(&n)
		return n == 1
	})
	var after int
	_ = f.pool.QueryRow(ctx, `select count(*) from deployments`).Scan(&after)
	if after != before {
		t.Fatal("a failed restore rolled the app back")
	}
}

// A newer push replaces a deploy waiting for a snapshot choice, so a
// forgotten question never holds the environment's deploys (#182).
func TestPipeline_NewerPushReplacesAWaitingDeploy(t *testing.T) {
	g := setupGit(t)
	pg, _ := g.withDatabases(t)
	g.wasDeployed(t, pg)
	g.group(t, []string{"migrate"}, g.web)
	g.h.mu.Lock()
	g.h.dbBytes = 12 << 30
	g.h.mu.Unlock()
	first, _ := g.onPush(t, "d-1", push(commit('a')))
	eventually(t, "the first deploy to ask", func() bool { return g.state(t, first[0]).Status == deploys.StatusWaiting })
	second, _ := g.onPush(t, "d-2", push(commit('b')))
	if d := g.wait(t, first[0]); d.Status != deploys.StatusCancelled || !strings.Contains(d.Reason, "replaced by a newer push (bbbbbbb)") {
		t.Fatalf("the waiting deploy = %s: %q", d.Status, d.Reason)
	}
	eventually(t, "the newer deploy to ask in turn", func() bool { return g.state(t, second[0]).Status == deploys.StatusWaiting })
}

// An app's first deploy: its new PostgreSQL holds nothing, so no snapshot is
// taken of it (it was not even running), and it starts before the release
// step (#1195).
func TestPipeline_NoSnapshotOfANewDatabase(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.withDatabases(t)
	f.group(t, []string{"npx", "prisma", "migrate", "deploy"}, f.web)
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if n := h.count(proto.JobSnapshot); n != 0 {
		t.Fatalf("%d snapshots of a new, empty database", n)
	}
	if n := h.count(proto.JobRelease); n != 1 {
		t.Fatalf("release steps = %d, want 1", n)
	}
}
