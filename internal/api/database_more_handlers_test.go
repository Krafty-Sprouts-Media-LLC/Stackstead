// #733: Add a database to a PostgreSQL part through the control server.
package api_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeMake makes databases, or fails with fail.
type fakeMake struct {
	mu   sync.Mutex
	jobs []proto.Job
	fail string
	err  error // the job's answer never came
}

func (f *fakeMake) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs = append(f.jobs, j)
	if f.err != nil {
		return proto.JobResult{}, f.err
	}
	return proto.JobResult{ID: j.ID, OK: f.fail == "", Message: f.fail, Step: string(j.Kind)}, nil
}

func TestAddADatabaseToAPart(t *testing.T) {
	jobs := &fakeMake{}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	_, env, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	add := base + "/databases/" + db + "/databases"

	// Not started: recorded, made at its first start; no job.
	if code, out := e.do(c, "POST", add, map[string]any{"name": "shop"}); code != 200 || out["started"] != false {
		t.Fatalf("add = %d %v", code, out)
	}
	if len(jobs.jobs) != 0 {
		t.Fatal("a job ran for a part that has not started")
	}
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `update services set live_settings = settings where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	// Started: the server makes it now.
	if code, out := e.do(c, "POST", add, map[string]any{"name": "blog"}); code != 200 || out["started"] != true {
		t.Fatalf("add = %d %v", code, out)
	}
	if len(jobs.jobs) != 1 || jobs.jobs[0].Kind != proto.JobDBMake || jobs.jobs[0].DBMake.Name != "blog" ||
		jobs.jobs[0].DBMake.Database.Name != "app" || strings.Join(jobs.jobs[0].DBMake.Database.Also, ",") != "shop" {
		t.Fatalf("jobs = %+v", jobs.jobs)
	}
	// The server could not: refused, and taken back.
	jobs.fail = "The database blog2 could not be made: no space left on device"
	if code, out := e.do(c, "POST", add, map[string]any{"name": "blog2"}); code != 422 || !strings.Contains(out["error"].(map[string]any)["message"].(string), "no space") {
		t.Fatalf("failed add = %d %v", code, out)
	}
	var names string
	_ = e.deps.Pool.QueryRow(ctx, `select settings->'database'->>'databases' from services where id = $1`, db).Scan(&names)
	if names != `["shop", "blog"]` {
		t.Fatalf("databases = %s", names)
	}
	// Never sent (the server is not connected): taken back too.
	jobs.fail, jobs.err = "", fleet.ErrNotConnected
	if code, _ := e.do(c, "POST", add, map[string]any{"name": "blog3"}); code != 422 {
		t.Fatalf("add with the server away = %d", code)
	}
	// Sent, but no answer came (#733 review): it may have been made, so the
	// name stays; the server makes it at the part's next backup if not.
	jobs.err = context.DeadlineExceeded
	if code, out := e.do(c, "POST", add, map[string]any{"name": "blog4"}); code != 200 || out["started"] != true || !strings.Contains(fmt.Sprint(out["waiting"]), "did not answer") {
		t.Fatalf("add with no answer = %d %v", code, out)
	}
	jobs.err = nil
	_ = e.deps.Pool.QueryRow(ctx, `select settings->'database'->>'databases' from services where id = $1`, db).Scan(&names)
	if names != `["shop", "blog", "blog4"]` {
		t.Fatalf("databases = %s, want blog4 kept and blog3 taken back", names)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "POST", add, map[string]any{"name": "x"}); code != 403 {
		t.Fatalf("developer = %d", code)
	}

	// The list: its main database, then the others with the parts linked to each.
	if code, out := e.do(dev, "POST", base+"/databases/"+db+"/link", map[string]any{"serviceIds": []string{web}, "database": "blog"}); code != 200 {
		t.Fatalf("link = %d %v", code, out)
	}
	code, out := e.do(dev, "GET", add, nil)
	list, _ := out["databases"].([]any)
	if code != 200 || out["main"] != "app" || len(list) != 3 {
		t.Fatalf("list = %d %v", code, out)
	}
	blog := list[1].(map[string]any)
	parts, _ := blog["parts"].([]any)
	if blog["name"] != "blog" || blog["variable"] != "DATABASE_URL_BLOG" || len(parts) != 1 || parts[0].(map[string]any)["name"] != "web" {
		t.Fatalf("blog = %v", blog)
	}
}
