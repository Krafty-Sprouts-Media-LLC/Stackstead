package deploys_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

// keep marks id as a MariaDB part converted into the managed database
// shop-mariadb and kept held stopped for its backups (#1532, #1535).
func (f *fixture) keep(t *testing.T, id uuid.UUID, held bool) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || jsonb_build_object('paused', $2::boolean) where id = $1`, id, held); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into mysql_conversions (id, workspace_id, part_id, kind, part_name, state, detail)
		values ($1, $2, $3, 'convert', 'shopdb', 'passed', jsonb_build_object('part', $4::text, 'newName', 'shop-mariadb'))`,
		uuid.Must(uuid.NewV7()), f.ws, id, id.String()); err != nil {
		t.Fatal(err)
	}
}

// #1558: a converted part kept for its backups is never started again by
// a deploy. Asked of itself (alone, or as a member of a deploy group) the
// deploy is refused and says what it became; a group deploy goes on
// without it.
func TestDeploy_KeptConvertedPartDoesNotRun(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	db := f.worker(t)
	f.keep(t, db, true)

	_, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &db, Tag: "v3", Trigger: deploys.TriggerDashboard})
	if err == nil || !strings.Contains(err.Error(), "became the managed database shop-mariadb") || !strings.Contains(err.Error(), "does not run") {
		t.Fatalf("a deploy of the kept part: %v", err)
	}

	g := f.group(t, nil, f.web, db)
	_, err = e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &db, Tag: "v3", Trigger: deploys.TriggerDashboard})
	if err == nil || !strings.Contains(err.Error(), "shop-mariadb") {
		t.Fatalf("a deploy of the kept part in a group: %v", err)
	}
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v3", Trigger: deploys.TriggerCI})
	if d.Status != deploys.StatusSucceeded || slices.Contains(d.ServiceIDs, db) || !slices.Contains(d.ServiceIDs, f.web) {
		t.Fatalf("group deploy = %s (%s), parts %v; want it to go on without the kept part", d.Status, d.Reason, d.ServiceIDs)
	}
	var live string
	if err := f.pool.QueryRow(ctx, `select coalesce(live_tag, '') from services where id = $1`, db).Scan(&live); err != nil || live == "v3" {
		t.Fatalf("the kept part went live at %q (%v)", live, err)
	}
}

// A part a person started again since (no longer held) is theirs, and
// deploys as any other.
func TestDeploy_ConvertedPartStartedAgainDeploys(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	db := f.worker(t)
	f.keep(t, db, false)
	d := f.deploy(t, e, deploys.Request{ServiceID: &db, Tag: "v3", Trigger: deploys.TriggerDashboard})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %s %s", d.Status, d.Reason)
	}
}

// #1563 item 1: a rollback to a deploy from before the conversion (whose
// settings hold no "paused") is refused for the kept part: it would start
// it again under its old name.
func TestDeploy_KeptConvertedPartIsNotRolledBack(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	db := f.worker(t)
	v1 := f.deploy(t, e, deploys.Request{ServiceID: &db, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.keep(t, db, true)
	if _, err := f.reg.Execute(context.Background(), "deploy.rollback", actions.Call{Actor: dev, WorkspaceID: f.ws,
		Input: json.RawMessage(`{"deploymentId":"` + v1.ID.String() + `"}`)}); err == nil || !strings.Contains(err.Error(), "became the managed database shop-mariadb") {
		t.Fatalf("a rollback of the kept part: %v", err)
	}
}

// #1563 item 2: a failed (undone) conversion, or another workspace's, does
// not make a part kept.
func TestDeploy_OnlyAPassedConversionOfThisWorkspaceKeeps(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	db := f.worker(t)
	f.keep(t, db, true)
	if _, err := f.pool.Exec(ctx, `update mysql_conversions set state = 'failed' where part_id = $1`, db); err != nil {
		t.Fatal(err)
	}
	other := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into mysql_conversions (id, workspace_id, part_id, kind, part_name, state, detail)
		values ($1, $2, $3, 'convert', 'shopdb', 'passed', '{"newName": "elsewhere"}')`, uuid.Must(uuid.NewV7()), other, db); err != nil {
		t.Fatal(err)
	}
	// Stopped, not kept: refused as any stopped part is, until someone chooses
	// Start (#2192), and never as one that became a managed database.
	_, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &db, Tag: "v3", Trigger: deploys.TriggerDashboard})
	if err == nil || strings.Contains(err.Error(), "managed database") || !strings.Contains(err.Error(), "Choose Start first") {
		t.Fatalf("a deploy of a part whose conversion failed: %v", err)
	}
}

// #1563 item 5: the deploy dialog's Check and Along do not list a kept part:
// its problems are not problems of the deploy, and what it would take along
// is not taken. Asked of the kept part alone, Check says it does not run
// (what Create would refuse).
func TestCheck_KeptConvertedPartIsLeftOut(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	db := f.worker(t)
	// A required variable nobody set: a problem of the part, if it were checked.
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"requiredVars":["NEEDED_FOR_KEPT"]}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	f.keep(t, db, true)
	g := f.group(t, nil, f.web, db)

	probs, err := e.Check(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, GroupID: &g, Tag: "v3"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range probs {
		if strings.Contains(p.What, "NEEDED_FOR_KEPT") {
			t.Fatalf("Check lists a problem of the kept part: %+v", p)
		}
	}

	probs, err = e.Check(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &db, Tag: "v3"})
	if err != nil || len(probs) != 1 || !strings.Contains(probs[0].What, "became the managed database shop-mariadb") || probs[0].ToDo == "" {
		t.Fatalf("Check of the kept part alone = %+v, %v", probs, err)
	}
	if along, err := e.Along(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &db}); err != nil || len(along) != 0 {
		t.Fatalf("Along of the kept part alone = %v, %v", along, err)
	}
}

// #1563 item 6: the Activity of a group deploy names the parts it deploys,
// not the kept part it left out.
func TestDeploy_ActivityDoesNotNameTheKeptPart(t *testing.T) {
	for _, action := range []string{"deploy.start", "deploy.request"} {
		t.Run(action, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			_, _ = newEngine(t, f)
			db := f.worker(t)
			f.keep(t, db, true)
			g := f.group(t, nil, f.web, db)
			in := `{"GroupID":"` + g.String() + `","Tag":"v3"}`
			if _, err := f.reg.Execute(ctx, action, actions.Call{Actor: dev, WorkspaceID: f.ws, Input: json.RawMessage(in)}); err != nil {
				t.Fatal(err)
			}
			var summary, kept string
			if err := f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = $2 order by at desc limit 1`, f.ws, action).Scan(&summary); err != nil {
				t.Fatal(err)
			}
			_ = f.pool.QueryRow(ctx, `select name from services where id = $1`, db).Scan(&kept)
			if strings.Contains(summary, kept) || !strings.Contains(summary, "web") {
				t.Fatalf("Activity = %q: names the kept part %q, or not the web part", summary, kept)
			}
		})
	}
}

// #1605: the Activity of a rollback of a group names the parts it really
// brings back, not a kept converted part it leaves out.
func TestRollback_ActivityDoesNotNameTheKeptPart(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	e, _ := newEngine(t, f)
	db := f.worker(t)
	g := f.group(t, nil, f.web, db)
	v1 := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.keep(t, db, true)
	if _, err := f.reg.Execute(ctx, "deploy.rollback", actions.Call{Actor: dev, WorkspaceID: f.ws,
		Input: json.RawMessage(`{"deploymentId":"` + v1.ID.String() + `"}`)}); err != nil {
		t.Fatal(err)
	}
	var summary, kept string
	if err := f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'deploy.rollback' order by at desc limit 1`, f.ws).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	_ = f.pool.QueryRow(ctx, `select name from services where id = $1`, db).Scan(&kept)
	if strings.Contains(summary, kept) || !strings.Contains(summary, "web") {
		t.Fatalf("Activity = %q: names the kept part %q, or not the web part", summary, kept)
	}
}
