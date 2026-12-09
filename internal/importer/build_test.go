// Tests for planning, building and copying a move: the Stackstead project
// and environments with their branch, databases keeping Dokploy's
// credentials and name, variables resolved into each service, the copy
// order, which services start before the switch, and a check that informs
// without blocking.
package importer_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// built connects, chooses, plans and builds the fake Dokploy's Shop.
func (w *world) built(t *testing.T) (string, uuid.UUID) {
	t.Helper()
	id := w.connect(t)
	w.choose(t, id)
	w.must(t, "import.plan", map[string]any{"id": id})
	out := w.must(t, "import.build", map[string]any{"id": id})
	return id, uuid.MustParse(out["projectId"].(string))
}

// service finds a service of the project by name.
func (w *world) service(t *testing.T, project uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select s.id from services s join environments e on e.id = s.environment_id
		where e.project_id = $1 and s.name = $2`, project, name).Scan(&id); err != nil {
		t.Fatalf("no service %s: %v", name, err)
	}
	return id
}

func (w *world) vars(t *testing.T, svc uuid.UUID) variables.Resolved {
	t.Helper()
	res, err := variables.Resolve(context.Background(), w.pool, w.box, w.ws, svc, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestBuildMakesProjectEnvironmentsAndBranches(t *testing.T) {
	w := newWorld(t)
	_, project := w.built(t)
	var name, env, branch string
	var server uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select p.name, e.name, e.git_branch, e.server_id from projects p join environments e on e.project_id = p.id
		where p.id = $1`, project).Scan(&name, &env, &branch, &server); err != nil {
		t.Fatal(err)
	}
	if name != "shop" || env != "production" || branch != "main" || server != w.server {
		t.Fatalf("project %s, environment %s on %s, branch %s", name, env, server, branch)
	}
}

func TestBuildKeepsDatabaseCredentialsAndAlias(t *testing.T) {
	w := newWorld(t)
	_, project := w.built(t)
	db := w.service(t, project, "db")
	res := w.vars(t, db)
	if res.Env["POSTGRES_USER"] != "shop" || res.Env["POSTGRES_DB"] != "shop" || len(res.Files) != 1 || string(res.Files[0].Content) != "s3cretPW" {
		t.Fatalf("database variables = %v", res.Env)
	}
	var raw []byte
	_ = w.pool.QueryRow(context.Background(), `select settings->'aliases' from services where id = $1`, db).Scan(&raw)
	var aliases []string
	_ = json.Unmarshal(raw, &aliases)
	if !slices.Equal(aliases, []string{"db-z9"}) {
		t.Fatalf("aliases = %s", raw)
	}
	if got := w.vars(t, w.service(t, project, "web")).Env["DATABASE_URL"]; got != "postgresql://shop:pw@db-z9:5432/shop" {
		t.Fatalf("web's DATABASE_URL = %q", got)
	}
}

func TestBuildResolvesVariablesWithoutSharedOnes(t *testing.T) {
	w := newWorld(t)
	_, project := w.built(t)
	if got := w.vars(t, w.service(t, project, "web")).Env["KEY"]; got != "sk_live_1" {
		t.Fatalf("KEY = %q", got)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from variables where workspace_id = $1 and name = 'SHARED'`, w.ws).Scan(&n)
	if n != 0 {
		t.Fatal("a project variable no service refers to was copied")
	}
}

// fakeJobs answers the helper's import jobs and records them.
type fakeJobs struct {
	mu   sync.Mutex
	jobs []proto.Job
}

func (f *fakeJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	f.mu.Lock()
	f.jobs = append(f.jobs, j)
	f.mu.Unlock()
	res := proto.JobResult{ID: j.ID, OK: true, Import: &proto.ImportResult{}}
	for _, it := range j.Import.Items {
		switch j.Kind {
		case proto.JobImportSurvey:
			res.Import.Survey = append(res.Import.Survey, proto.SurveyItem{ID: it.ID, Container: it.Name + ".1.abc"})
		case proto.JobImportCopy:
			res.Import.Copied = append(res.Import.Copied, proto.CopyStat{ID: it.ID, Bytes: 100})
		case proto.JobImportCheck:
			res.Import.Counts = append(res.Import.Counts, proto.ImportCount{Item: it.ID, What: "files", There: 10, Here: 9})
		}
	}
	return res, nil
}

func (f *fakeJobs) copies() []string {
	var out []string
	for _, j := range f.jobs {
		if j.Kind == proto.JobImportCopy {
			for _, it := range j.Import.Items {
				out = append(out, it.Kind)
			}
		}
	}
	return out
}

type fakeDeployer struct{ calls [][]uuid.UUID }

func (f *fakeDeployer) Deploy(_ context.Context, req deploys.Request) (uuid.UUID, error) {
	f.calls = append(f.calls, req.ServiceIDs)
	return uuid.New(), nil
}

func (w *world) copied(t *testing.T) (string, uuid.UUID, *fakeJobs, *fakeDeployer, error) {
	t.Helper()
	id, project := w.built(t)
	if _, err := w.pool.Exec(context.Background(), `update import_hosts set fingerprint = 'SHA256:x', confirmed_at = now() where move_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	jobs, dep := &fakeJobs{}, &fakeDeployer{}
	r := w.runner
	r.Jobs, r.Engine = jobs, dep
	err := r.Copy(context.Background(), w.ws, uuid.MustParse(id), nil)
	return id, project, jobs, dep, err
}

func TestCopyOrderDatabasesFilesImages(t *testing.T) {
	w := newWorld(t)
	_, _, jobs, _, err := w.copied(t)
	if err != nil {
		t.Fatal(err)
	}
	if got := jobs.copies(); !slices.Equal(got, []string{"postgres", "redis", "volume", "image", "image"}) {
		t.Fatalf("copy order = %v", got)
	}
	for _, j := range jobs.jobs {
		if j.Kind == proto.JobImportCopy && j.Import.Items[0].Kind == "postgres" && j.Import.Items[0].Container != "db-z9.1.abc" {
			t.Fatalf("postgres copy = %+v", j.Import.Items[0])
		}
	}
}

func TestOnlyWebServicesDeployBeforeSwitch(t *testing.T) {
	w := newWorld(t)
	_, project, _, dep, err := w.copied(t)
	if err != nil {
		t.Fatal(err)
	}
	db, web, cache := w.service(t, project, "db"), w.service(t, project, "web"), w.service(t, project, "cache")
	if len(dep.calls) != 2 || !slices.Equal(dep.calls[0], []uuid.UUID{db}) || !slices.Equal(dep.calls[1], []uuid.UUID{web, cache}) {
		t.Fatalf("deploys = %v, want Postgres (to load into), then web and Redis once its data is there; api waits", dep.calls)
	}
}

func TestInformationCheckDoesNotBlock(t *testing.T) {
	w := newWorld(t)
	id, _, _, _, err := w.copied(t)
	if err != nil {
		t.Fatalf("a check that found differences stopped the copy: %v", err)
	}
	var checked, copied int
	_ = w.pool.QueryRow(context.Background(), `select count(*) filter (where counts is not null and checked_at is not null), count(*) filter (where state = 'copied')
		from import_items where move_id = $1`, id).Scan(&checked, &copied)
	if checked < 2 || copied < 3 {
		t.Fatalf("checked %d, copied %d", checked, copied)
	}
}

// #1462 review: the server is asked again as the build and each copy start.
// An instance admin who took apps off it since it was chosen stops both,
// and nothing is built or copied there.
func TestBuildAndCopyRefusedWhenTheServerStoppedTakingApps(t *testing.T) {
	w := newWorld(t)
	id := w.connect(t)
	w.choose(t, id)
	w.must(t, "import.plan", map[string]any{"id": id})
	w.refuse.Store(true)
	if _, err := w.exec(owner, "import.build", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "the machine the control server itself runs on") {
		t.Fatalf("build onto a machine that takes no apps = %v", err)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from projects where workspace_id = $1`, w.ws).Scan(&n)
	if n != 0 {
		t.Fatalf("%d projects were made", n)
	}
	w.refuse.Store(false)
	w.must(t, "import.build", map[string]any{"id": id})
	w.refuse.Store(true)
	if _, err := w.exec(owner, "import.copy", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "the machine the control server itself runs on") {
		t.Fatalf("copy onto a machine that takes no apps = %v", err)
	}
	var state string
	_ = w.pool.QueryRow(context.Background(), `select state from import_moves where id = $1`, id).Scan(&state)
	if state == "copying" {
		t.Fatal("the copy started")
	}
	// The switch asks again too (#1649 review): it stops the apps on Dokploy
	// and copies the last changes onto the server.
	if _, err := w.pool.Exec(context.Background(), `update import_moves set state = 'copying' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(owner, "import.switch", map[string]any{"id": id, "itemIds": []string{uuid.NewString()}}); err == nil || !strings.Contains(err.Error(), "the machine the control server itself runs on") {
		t.Fatalf("switch onto a machine that takes no apps = %v", err)
	}
}
