package importer_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// schedule gives the move a schedule of web (a1) that became a service.
func (w *world) schedule(t *testing.T, move string, project uuid.UUID) (item, svc uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	svc, item = uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings)
		select $1, $2, environment_id, 'app', 'nightly', 'org/web', 'v1', '{"schedule":"0 3 * * *"}' from services where id = $3`, svc, w.ws, w.service(t, project, "web")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into import_items (id, move_id, key, kind, name, dokploy_id, grade, becomes, state, service_id)
		values ($1, $2, 'schedule:s1', 'schedule', 'nightly', 's1', 'comes', '{"Kind":"scheduled","Of":"a1"}', 'planned', $3)`, item, move, svc); err != nil {
		t.Fatal(err)
	}
	return item, svc
}

// #2302: an app started on Dokploy again keeps its schedules there, so the
// move can be finished.
func TestSchedulesStayWithTheirApp(t *testing.T) {
	w := newWorld(t)
	id, project, _ := w.switchReady(t)
	item, _ := w.schedule(t, id, project)
	w.setState(t, id, "application:a1", "failed")
	w.must(t, "import.start_on_dokploy", map[string]any{"id": id, "itemId": w.itemID(t, id, "application:a1")})
	if state, detail := w.itemState(t, item.String()); state != "stays" {
		t.Fatalf("the schedule of an app left on Dokploy is %s (%s)", state, detail)
	}
}

// #2298: a schedule runs with its app's variables, as its note says.
func TestAScheduleGetsItsAppsVariables(t *testing.T) {
	dokployWebSchedule = `{"scheduleId":"s1","name":"digest","cronExpression":"0 3 * * *","command":"php artisan digest","scheduleType":"application","enabled":true}`
	t.Cleanup(func() { dokployWebSchedule = "" })
	w := newWorld(t)
	_, project := w.built(t)
	web, digest := w.vars(t, w.service(t, project, "web")), w.vars(t, w.service(t, project, "web-digest"))
	if len(web.Env) == 0 || digest.Env["KEY"] != web.Env["KEY"] || digest.Env["DATABASE_URL"] != web.Env["DATABASE_URL"] {
		t.Fatalf("web has %v, its schedule %v", web.Env, digest.Env)
	}
}

// #2302: what has nothing to copy is ready to switch, or to leave behind,
// with the rest: it waited for a copy that never came.
func TestNothingToCopyIsReady(t *testing.T) {
	w := newWorld(t)
	id, project, _, _, err := w.copied(t)
	if err != nil {
		t.Fatal(err)
	}
	item := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(context.Background(), `insert into import_items (id, move_id, key, kind, name, dokploy_id, grade, becomes, state, service_id)
		values ($1, $2, 'compose:c9', 'compose', 'stats', 'c9', 'comes', '{"Kind":"compose"}', 'planned', $3)`, item, id, w.service(t, project, "web")); err != nil {
		t.Fatal(err)
	}
	sched, _ := w.schedule(t, id, project)
	if err := w.runner.Copy(context.Background(), w.ws, uuid.MustParse(id), nil); err != nil {
		t.Fatal(err)
	}
	if state, _ := w.itemState(t, item.String()); state != "copied" {
		t.Fatalf("a stack with no volumes is %s after the copy", state)
	}
	if state, _ := w.itemState(t, sched.String()); state != "planned" {
		t.Fatalf("a schedule is %s: it goes with its app", state)
	}
}

// failJobs answers as next does, but fails the kinds named.
type failJobs struct {
	importer.Jobs
	fail func(proto.Job) bool
}

func (f failJobs) RunJob(ctx context.Context, s uuid.UUID, j proto.Job, l func(proto.JobLog)) (proto.JobResult, error) {
	if f.fail(j) {
		return proto.JobResult{}, errors.New("the server did not answer")
	}
	return f.Jobs.RunJob(ctx, s, j, l)
}

// #2300: a server that does not answer before anything stops fails the
// switch with its reason; nothing is left "switching".
func TestSwitchThatCannotStartSaysSo(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	w.runner.Jobs = failJobs{s, func(j proto.Job) bool { return j.Kind == proto.JobImportSurvey }}
	picked := w.webAndDB(t, id)
	if err := w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), picked); err == nil {
		t.Fatal("no error")
	}
	for _, it := range picked {
		if state, detail := w.itemState(t, it.String()); state != "failed" || !strings.Contains(detail, "did not answer") || !strings.Contains(detail, "Nothing was stopped") {
			t.Errorf("%s is %s (%s)", it, state, detail)
		}
	}
	if len(s.log) != 0 {
		t.Fatalf("something was done: %v", s.log)
	}
}

// failDeployer fails every deploy.
type failDeployer struct{}

func (failDeployer) Deploy(context.Context, deploys.Request) (uuid.UUID, error) {
	return uuid.Nil, errors.New("the server has no room")
}

// #2299: a copy that fails before anything was copied goes back a step, with
// why, where it is tried again or cancelled.
func TestCopyThatCannotStartGoesBackAStep(t *testing.T) {
	ctx := context.Background()
	for name, breakIt := range map[string]func(*world){
		"the databases do not deploy": func(w *world) { w.runner.Engine = failDeployer{} },
		"the server does not answer": func(w *world) {
			w.runner.Jobs = failJobs{&fakeJobs{}, func(j proto.Job) bool { return j.Kind == proto.JobImportSurvey }}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id, _ := w.built(t)
			if _, err := w.pool.Exec(ctx, `update import_hosts set fingerprint = 'SHA256:x', confirmed_at = now() where move_id = $1`, id); err != nil {
				t.Fatal(err)
			}
			w.runner.Jobs, w.runner.Engine = &fakeJobs{}, &fakeDeployer{}
			breakIt(w)
			if _, err := w.pool.Exec(ctx, `update import_moves set state = 'copying' where id = $1`, id); err != nil {
				t.Fatal(err)
			}
			if err := w.runner.Copy(ctx, w.ws, uuid.MustParse(id), nil); err == nil {
				t.Fatal("no error")
			}
			m, err := importer.GetMove(ctx, w.pool, w.ws, uuid.MustParse(id))
			if err != nil || m.State != importer.StatePlanned || m.Error == "" {
				t.Fatalf("the move is %s with error %q (%v)", m.State, m.Error, err)
			}
			w.must(t, "import.cancel", map[string]any{"id": id})
		})
	}
}

// A copy of more items that cannot start fails those, and keeps what was
// copied before.
func TestCopyOfTheRestThatCannotStartFailsTheRest(t *testing.T) {
	w := newWorld(t)
	id, _, _, _, err := w.copied(t)
	if err != nil {
		t.Fatal(err)
	}
	w.setState(t, id, "postgres:pg1", "planned")
	w.runner.Engine = failDeployer{}
	_ = w.runner.Copy(context.Background(), w.ws, uuid.MustParse(id), []uuid.UUID{uuid.MustParse(w.itemID(t, id, "postgres:pg1"))})
	if state, detail := w.itemState(t, w.itemID(t, id, "postgres:pg1")); state != "failed" || !strings.Contains(detail, "no room") {
		t.Fatalf("db is %s (%s)", state, detail)
	}
	if state, _ := w.itemState(t, w.itemID(t, id, "redis:rd1")); state != "copied" {
		t.Fatalf("cache, copied before, is %s", state)
	}
}

// An item whose files failed stays failed when its image was copied.
func TestAFailedCopyIsNotHiddenByItsImage(t *testing.T) {
	w := newWorld(t)
	id, _, _, _, err := w.copied(t)
	if err != nil {
		t.Fatal(err)
	}
	w.runner.Jobs = failJobs{&fakeJobs{}, func(j proto.Job) bool {
		return j.Kind == proto.JobImportCopy && slices.ContainsFunc(j.Import.Items, func(i proto.ImportItem) bool { return i.Kind == "volume" })
	}}
	_ = w.runner.Copy(context.Background(), w.ws, uuid.MustParse(id), nil)
	if state, _ := w.itemState(t, w.itemID(t, id, "application:a1")); state != "failed" {
		t.Fatalf("web, whose files were not copied, is %s", state)
	}
}
