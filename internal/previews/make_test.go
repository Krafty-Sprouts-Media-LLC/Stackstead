// #1306 step 4a: a ready preview's copy is made with what a preview drops
// or caps and the variables its kind gets; a closed one's is deleted.
package previews_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// source gives staging's web big settings, a scheduled job, and three of
// web's own variables: a plain one, a secret let into previews and one not.
func (fl *follow) source(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	s := services.Defaults()
	s.Replicas, s.MemoryBytes, s.CPU = 3, 2<<30, 2
	s.Ports = []services.Port{{Host: 8080, Container: 80}}
	s.FromVars = map[string]string{services.FromMemory: "${WEB_MEMORY:-2g}"}
	b, _ := json.Marshal(s)
	if _, err := fl.pool.Exec(ctx, `update services set settings = $2 where id = $1`, fl.web, b); err != nil {
		t.Fatal(err)
	}
	cron := fl.must(t, as(tenancy.RoleOwner), "service.create", map[string]any{"environmentId": fl.stg, "name": "nightly", "image": "app"})["id"].(uuid.UUID)
	if _, err := fl.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{schedule}', '"0 3 * * *"') where id = $1`, cron); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		name, value string
		secret, in  bool
	}{{"PLAIN", "plain-value", false, false}, {"LET_IN", "let-in-value", true, true}, {"KEPT_OUT", "kept-out-value", true, false}} {
		if err := variables.Insert(ctx, fl.pool, fl.box, fl.ws, fl.stg, &fl.web, v.name, v.value, variables.Meta{Secret: v.secret, Version: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := fl.pool.Exec(ctx, `update variables set in_previews = $2 where service_id = $1 and name = $3`, fl.web, v.in, v.name); err != nil {
			t.Fatal(err)
		}
	}
}

// copyOf is preview #n's copy and its web part.
func (fl *follow) copyOf(t *testing.T, n int) (env uuid.UUID, web services.Service) {
	t.Helper()
	ctx := context.Background()
	if err := fl.pool.QueryRow(ctx, `select environment_id from previews where project_id = $1 and number = $2`, fl.project, n).Scan(&env); err != nil {
		t.Fatalf("#%d has no copy: %v", n, err)
	}
	list, err := services.InEnvironment(ctx, fl.pool, fl.ws, env)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.Name == "web" {
			return env, s
		}
	}
	t.Fatalf("#%d's copy has no web: %+v", n, list)
	return
}

func (fl *follow) value(t *testing.T, svc uuid.UUID, name string) string {
	t.Helper()
	v, err := variables.ValueOf(context.Background(), fl.pool, fl.box, fl.ws, svc, name)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMake_InsidePullRequestsCopy(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.source(t)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	if s, why := fl.preview(t, 12); s != previews.StateMaking {
		t.Fatalf("state %q %q", s, why)
	}
	env, web := fl.copyOf(t, 12)
	var name string
	var pr *int
	var server uuid.UUID
	_ = fl.pool.QueryRow(ctx, `select name, pull_request, server_id from environments where id = $1`, env).Scan(&name, &pr, &server)
	if name != "pr-12" || pr == nil || *pr != 12 || server != fl.srv {
		t.Fatalf("copy %q pr %v server %v", name, pr, server)
	}
	st := web.Settings
	if st.Replicas != 1 || len(st.Ports) != 0 || st.MemoryBytes != deploys.PreviewMemoryBytes || st.CPU != deploys.PreviewCPU || st.FromVars[services.FromMemory] != "" {
		t.Fatalf("web as a preview runs it: %+v", st)
	}
	var buildSHA string
	var outside bool
	var notRun []string
	_ = fl.pool.QueryRow(ctx, `select build_sha, copy_outside, not_run from previews where number = 12`).Scan(&buildSHA, &outside, &notRun)
	if buildSHA != "aaaaaaa1" || outside || !slices.Equal(notRun, []string{"nightly"}) {
		t.Fatalf("build %q outside %v not run %v", buildSHA, outside, notRun)
	}
	if fl.value(t, web.ID, "PLAIN") != "plain-value" || fl.value(t, web.ID, "LET_IN") != "let-in-value" {
		t.Fatal("an inside preview lacks its plain variable or a secret let into previews")
	}
	if fl.value(t, web.ID, "KEPT_OUT") != "" || !slices.Contains(web.Settings.RequiredVars, "KEPT_OUT") {
		t.Fatalf("a secret not let in: value copied, or not asked for (%v)", web.Settings.RequiredVars)
	}
	var said int
	_ = fl.pool.QueryRow(ctx, `select count(*) from activity where action = 'preview.make'`).Scan(&said)
	if said != 1 {
		t.Fatalf("activity lines %d", said)
	}
	// A new commit deploys into the copy it has: no second copy.
	fl.gh.prs[12] = open(12, "aaaaaaa2")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	var copies int
	_ = fl.pool.QueryRow(ctx, `select count(*) from environments where project_id = $1 and pull_request is not null`, fl.project).Scan(&copies)
	if copies != 1 {
		t.Fatalf("%d copies", copies)
	}
	// Review of #1393: it builds the new commit, not the one it was made at.
	var state string
	_ = fl.pool.QueryRow(ctx, `select build_sha, state from previews where number = 12`).Scan(&buildSHA, &state)
	if buildSHA != "aaaaaaa2" || state != previews.StateMaking {
		t.Fatalf("after a push: build %q, state %q", buildSHA, state)
	}
	// And again.
	fl.gh.prs[12] = open(12, "aaaaaaa3")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	_ = fl.pool.QueryRow(ctx, `select build_sha from previews where number = 12`).Scan(&buildSHA)
	if buildSHA != "aaaaaaa3" {
		t.Fatalf("after a second push: build %q", buildSHA)
	}
}

func TestMake_OutsidePullRequestGetsNoVariables(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.source(t)
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 61); s != previews.StateWaitingApproval {
		t.Fatalf("made before an approval: %q", s)
	}
	fl.must(t, as(tenancy.RoleAdmin), "preview.allow", map[string]any{"previewId": fl.id(t, 61), "sha": "bbbbbbb1"})
	fl.eng.CopiesDue(ctx)
	_, web := fl.copyOf(t, 61)
	for _, n := range []string{"PLAIN", "LET_IN", "KEPT_OUT"} {
		if fl.value(t, web.ID, n) != "" {
			t.Fatalf("an outside preview got %s", n)
		}
	}
	var n int
	_ = fl.pool.QueryRow(ctx, `select count(*) from variables v join environments e on e.id = v.environment_id where e.pull_request = 61`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d variables in an outside preview", n)
	}
	var buildSHA string
	var outside bool
	_ = fl.pool.QueryRow(ctx, `select build_sha, copy_outside from previews where number = 61`).Scan(&buildSHA, &outside)
	if buildSHA != "bbbbbbb1" || !outside {
		t.Fatalf("build %q outside %v", buildSHA, outside)
	}
}

// What let it be ready is checked again when the copy is made.
func TestMake_ChecksAgain(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	fl.must(t, as(tenancy.RoleAdmin), "preview.allow", map[string]any{"previewId": fl.id(t, 61), "sha": "bbbbbbb1"})
	// Its head moved under it (as a read would leave it): no copy on the
	// old approval.
	if _, err := fl.pool.Exec(ctx, `update previews set head_sha = 'bbbbbbb2' where number = 61`); err != nil {
		t.Fatal(err)
	}
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 61); s != previews.StateWaitingApproval {
		t.Fatalf("made on an old approval: %q", s)
	}
	// Switched off meanwhile.
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if _, err := fl.pool.Exec(ctx, `update preview_rules set enabled = false`); err != nil {
		t.Fatal(err)
	}
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateOff {
		t.Fatalf("made while off: %q", s)
	}
}

func TestMake_WaitsForRoomOnTheServer(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	if _, err := fl.pool.Exec(ctx, `update servers set mem_total_bytes = 256::bigint << 20 where id = $1`, fl.srv); err != nil {
		t.Fatal(err)
	}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateWaiting || !strings.Contains(why, "of room for new apps") {
		t.Fatalf("state %q %q", s, why)
	}
	if _, err := fl.pool.Exec(ctx, `update servers set mem_total_bytes = 8::bigint << 30 where id = $1`, fl.srv); err != nil {
		t.Fatal(err)
	}
	if _, err := fl.pool.Exec(ctx, `insert into server_metrics (server_id, at, disk_used_bytes) values ($1, now() + interval '1 second', 39::bigint << 30)`, fl.srv); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, why := fl.preview(t, 12); s != previews.StateWaiting || !strings.Contains(why, "less than 2 GB of disk free") {
		t.Fatalf("state %q %q", s, why)
	}
}

// A copy that can't be made leaves nothing behind and holds no place.
func TestMake_FailedLeavesNothing(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": fl.project, "name": "pr-12", "serverId": fl.srv})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	if s, why := fl.preview(t, 12); s != "failed" || !strings.Contains(why, "Could not make the copy") {
		t.Fatalf("state %q %q", s, why)
	}
	var n int
	_ = fl.pool.QueryRow(ctx, `select count(*) from environments where pull_request is not null`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d half-made copies", n)
	}
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 1})
	fl.gh.prs[13] = open(13, "aaaaaaa3")
	fl.deliver(t, 13)
	if s, _ := fl.preview(t, 13); s != previews.StateReady {
		t.Fatalf("#13 = %q: the failed one holds the app's one place", s)
	}
}

// Nothing but the previews engine deploys a preview copy: not by hand, not
// any other trigger.
func TestMake_NothingDeploysACopy(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	env, web := fl.copyOf(t, 12)
	_, err := deploys.Create(ctx, fl.pool, deploys.Deployment{WorkspaceID: fl.ws, EnvironmentID: env, ServiceID: &web.ID, Trigger: deploys.TriggerDashboard})
	if err == nil || !strings.Contains(err.Error(), "deploys only that pull request's commits") {
		t.Fatalf("deployed by hand: %v", err)
	}
	if _, err := fl.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, tag, snapshot, started_by)
		values ($1, $2, $3, $4, '{}', 'dashboard', 'x', '{}', 'test')`, uuid.Must(uuid.NewV7()), fl.ws, env, web.ID); err == nil ||
		!strings.Contains(err.Error(), "a preview deploys only its pull request's commit") {
		t.Fatalf("the database let a deployment of a preview in: %v", err)
	}
}

func TestMake_ClosedCopyIsDeleted(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	var told []uuid.UUID
	fl.eng.Gone = func(_ context.Context, server uuid.UUID) error { told = append(told, server); return nil }
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	env, _ := fl.copyOf(t, 12)
	closed := open(12, "aaaaaaa1")
	closed.State = "closed"
	fl.gh.prs[12] = closed
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	var n int
	_ = fl.pool.QueryRow(ctx, `select count(*) from environments where id = $1`, env).Scan(&n)
	if n != 0 {
		t.Fatal("the closed preview's copy is still there")
	}
	var copyID *uuid.UUID
	_ = fl.pool.QueryRow(ctx, `select environment_id from previews where number = 12`).Scan(&copyID)
	if copyID != nil || !slices.Equal(told, []uuid.UUID{fl.srv}) {
		t.Fatalf("copy %v told %v", copyID, told)
	}
	_ = fl.pool.QueryRow(ctx, `select count(*) from activity where action = 'preview.delete'`).Scan(&n)
	if n != 1 {
		t.Fatalf("activity lines %d", n)
	}
	// Staging and production are untouched.
	_ = fl.pool.QueryRow(ctx, `select count(*) from environments where id in ($1, $2)`, fl.stg, fl.prod).Scan(&n)
	if n != 2 {
		t.Fatal("deleting a preview touched another copy")
	}
}

// Only a preview copy of its own pull request is ever deleted.
func TestMake_DeletesOnlyItsOwnPreview(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	// A row pointing at staging (never so; as if it were tampered with).
	if _, err := fl.pool.Exec(ctx, `update previews set environment_id = $1, state = 'closed', closed_at = now(), remove_at = now() where number = 12`, fl.stg); err != nil {
		t.Fatal(err)
	}
	fl.eng.CopiesDue(ctx)
	var n int
	_ = fl.pool.QueryRow(ctx, `select count(*) from environments where id = $1`, fl.stg).Scan(&n)
	if n != 1 {
		t.Fatal("staging was deleted as a preview")
	}
}

// From production, an inside preview gets no secret, even one marked.
func TestMake_NoSecretFromProduction(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.source(t)
	if _, err := fl.pool.Exec(ctx, `update projects set production_env_id = $2 where id = $1`, fl.project, fl.stg); err != nil {
		t.Fatal(err)
	}
	from, err := projects.GetEnvironment(ctx, fl.pool, actions.Actor{Kind: actions.ActorSystem}, fl.ws, fl.stg)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := fl.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	made, err := deploys.CopyForPreview(ctx, tx, fl.box, fl.ws, from, 9, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	list, _ := services.InEnvironment(ctx, fl.pool, fl.ws, made.EnvironmentID)
	for _, s := range list {
		if s.Name == "web" {
			if fl.value(t, s.ID, "LET_IN") != "" || fl.value(t, s.ID, "PLAIN") != "plain-value" {
				t.Fatal("production's secret reached a preview, or its plain variable did not")
			}
			return
		}
	}
	t.Fatal("no web in the copy")
}

// Review of step 4a: previews take no backups, and their databases are
// capped like every part.
func TestMake_DatabasesCappedAndNoBackups(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	if _, err := fl.pool.Exec(ctx, `insert into backup_policies (id, workspace_id, name, every, keep_daily, is_default) values ($1, $2, 'Daily', 'day', 7, true)`,
		uuid.Must(uuid.NewV7()), fl.ws); err != nil {
		t.Fatal(err)
	}
	stg, err := projects.GetEnvironment(ctx, fl.pool, actions.Actor{Kind: actions.ActorSystem}, fl.ws, fl.stg)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := fl.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	db, err := databases.Create(ctx, tx, fl.box, fl.ws, stg, "db", databases.Settings{Engine: "postgres", Version: "18", Archive: true, Timeline: "t1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update services set settings = jsonb_set(settings, '{memoryBytes}', to_jsonb(4::bigint << 30)) where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	env, _ := fl.copyOf(t, 12)
	var backups int
	_ = fl.pool.QueryRow(ctx, `select count(*) from service_backup b join services s on s.id = b.service_id where s.environment_id = $1`, env).Scan(&backups)
	if backups != 0 {
		t.Fatalf("%d of the preview's parts are backed up", backups)
	}
	list, _ := services.InEnvironment(ctx, fl.pool, fl.ws, env)
	for _, s := range list {
		if s.Kind != services.KindDatabase {
			continue
		}
		ds, err := databases.Of(s)
		if err != nil {
			t.Fatal(err)
		}
		if s.Settings.MemoryBytes != deploys.PreviewMemoryBytes || s.Settings.CPU != deploys.PreviewCPU || ds.Archive || ds.Timeline != "" {
			t.Fatalf("preview database: memory %d cpu %v archive %v %q", s.Settings.MemoryBytes, s.Settings.CPU, ds.Archive, ds.Timeline)
		}
		return
	}
	t.Fatal("the preview has no database")
}

// Review of #1393: a preview's deploy group has no image repository, so
// nothing of the pull request goes to, or is watched for in, the app's own.
func TestMake_GroupHasNoImageRepository(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	g := fl.must(t, as(tenancy.RoleOwner), "group.create", map[string]any{"environmentId": fl.stg, "name": "booking", "imageRepo": "ghcr.io/org/web"})["id"].(uuid.UUID)
	fl.must(t, as(tenancy.RoleOwner), "service.set_group", map[string]any{"serviceId": fl.web, "groupId": g})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	env, web := fl.copyOf(t, 12)
	var repo string
	var name string
	if err := fl.pool.QueryRow(ctx, `select name, image_repo from deploy_groups where environment_id = $1`, env).Scan(&name, &repo); err != nil {
		t.Fatal(err)
	}
	if name != "booking" || repo != "" || web.GroupID == nil {
		t.Fatalf("the copy's group %q takes images from %q (web in a group: %v)", name, repo, web.GroupID != nil)
	}
	_ = fl.pool.QueryRow(ctx, `select image_repo from deploy_groups where id = $1`, g).Scan(&repo)
	if repo != "ghcr.io/org/web" {
		t.Fatalf("the source's group changed: %q", repo)
	}
}

// A copy whose source stops being this repository's is closed, never left
// on an off row.
func TestMake_CopyNeverLeftOff(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	fl.copyOf(t, 12)
	// A new commit makes it ready; then the rules lose their source.
	if _, err := fl.pool.Exec(ctx, `update previews set state = 'ready', head_sha = 'aaaaaaa2' where number = 12`); err != nil {
		t.Fatal(err)
	}
	if _, err := fl.pool.Exec(ctx, `update services set source = jsonb_set(source, '{active}', '"image"') where id = $1`, fl.web); err != nil {
		t.Fatal(err)
	}
	fl.eng.CopiesDue(ctx)
	if s, why := fl.preview(t, 12); s != previews.StateClosed {
		t.Fatalf("state %q %q", s, why)
	}
}

// #2050: a server's room for a preview is measured: what the server really
// used at its most this week, its margin kept, and the limits of a part added
// within the hour until the server's measure includes it.
func TestServerRoomIsMeasured(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := fl.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`update servers set mem_total_bytes = 8::bigint << 30 where id = $1`, fl.srv)
	other := fl.must(t, as(tenancy.RoleOwner), "project.create", map[string]any{"name": "Big"})
	env := fl.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": other["id"], "name": "production", "serverId": fl.srv})["id"]
	big := fl.must(t, as(tenancy.RoleOwner), "service.create", map[string]any{"environmentId": env, "name": "big", "image": "x"})["id"]
	// Just added with a 12 GiB limit: it counts its limit, and the preview waits.
	exec(`update services set settings = settings || '{"memoryBytes": 12884901888}', live_settings = settings || '{"memoryBytes": 12884901888}' where id = $1`, big)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateWaiting || !strings.Contains(why, "0 MB of room for new apps") {
		t.Fatalf("state %q %q", s, why)
	}
	// A day on, the server's measure includes it, and it used little: the preview is made.
	exec(`update services set created_at = now() - interval '1 day' where id = $1`, big)
	exec(`insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values (60, 'server', $1, 'mem', now() - interval '1 hour', $2, $2, $2)`,
		fl.srv.String(), float64(1<<30))
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, why := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("state %q %q: the limit counted, not what the server uses", s, why)
	}
	// The server used 6.9 GiB at its most: under 128 MB past the 1 GiB margin, so the next waits.
	exec(`insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values (60, 'server', $1, 'mem', now() - interval '2 hours', $2, $2, $2)`,
		fl.srv.String(), float64(6900<<20))
	fl.gh.prs[13] = open(13, "aaaaaaa3")
	fl.deliver(t, 13)
	if s, why := fl.preview(t, 13); s != previews.StateWaiting || !strings.Contains(why, "of room for new apps") {
		t.Fatalf("state %q %q", s, why)
	}
}
