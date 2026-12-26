// Tests for looking inside a database through the control server: who may
// (admins and owners; developers only where allowed; never viewers), the
// question recorded in Activity and its answer never, and the job sent.
package api_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeInside answers look-inside jobs with a fixed answer.
type fakeInside struct {
	mu   sync.Mutex
	jobs []proto.Job
}

func (f *fakeInside) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs = append(f.jobs, j)
	secret := "a-secret-row-value"
	res := &proto.DBQueryResult{Columns: []string{"email"}, Rows: [][]*string{{&secret}}, RowCount: 1, Ms: 4}
	if j.DBQuery.Mode == proto.DBQueryTables {
		res = &proto.DBQueryResult{Tables: []proto.DBTable{{Name: "tasks", SizeBytes: 1 << 20, Rows: 612004}}}
	}
	return proto.JobResult{ID: j.ID, OK: true, Step: string(j.Kind), DBQuery: res}, nil
}

func TestLookInsideWhoMayAndWhatIsRecorded(t *testing.T) {
	jobs := &fakeInside{}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	_, env, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	inside := base + "/services/" + db + "/inside"

	code, out := e.do(c, "GET", inside+"/tables", nil)
	if tables, _ := out["tables"].([]any); code != 200 || len(tables) != 1 {
		t.Fatalf("tables = %d %v", code, out)
	}
	code, out = e.do(c, "POST", inside+"/query", map[string]any{"sql": "SELECT email FROM users"})
	if code != 200 || out["rowCount"] != 1.0 {
		t.Fatalf("query = %d %v", code, out)
	}
	jobs.mu.Lock()
	last := jobs.jobs[len(jobs.jobs)-1]
	jobs.mu.Unlock()
	if last.Kind != proto.JobDBQuery || last.DBQuery.Mode != proto.DBQueryRead || last.DBQuery.SQL != "SELECT email FROM users" || last.DBQuery.Database.User != "app" {
		t.Fatalf("job = %+v %+v", last, last.DBQuery)
	}
	var summary string
	_ = e.deps.Pool.QueryRow(context.Background(), `select summary from activity where action = 'database.inside.query'`).Scan(&summary)
	if !strings.Contains(summary, "SELECT email FROM users") || strings.Contains(summary, "a-secret-row-value") {
		t.Fatalf("activity = %q: want the question and never the answer", summary)
	}
	var all string
	_ = e.deps.Pool.QueryRow(context.Background(), `select coalesce(string_agg(summary || coalesce(detail::text, ''), ' '), '') from activity`).Scan(&all)
	if strings.Contains(all, "a-secret-row-value") {
		t.Fatal("an answer reached Activity")
	}

	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if code, out := e.do(dev, "POST", inside+"/query", map[string]any{"sql": "SELECT 1"}); code != 403 {
		t.Fatalf("developer without the switch = %d %v", code, out)
	}
	if code, _ := e.do(dev, "GET", inside+"/tables", nil); code != 403 {
		t.Fatalf("developer tables without the switch = %d", code)
	}
	if code, _ := e.do(viewer, "POST", inside+"/query", map[string]any{"sql": "SELECT 1"}); code != 403 {
		t.Fatalf("viewer = %d", code)
	}
	if code, out := e.do(c, "PUT", base+"/databases/"+db+"/tunnel-access", map[string]any{"allow": true}); code != 200 {
		t.Fatalf("allow developers = %d %v", code, out)
	}
	if code, out := e.do(dev, "POST", inside+"/query", map[string]any{"sql": "SELECT 1"}); code != 200 {
		t.Fatalf("developer with the switch = %d %v", code, out)
	}
	if code, _ := e.do(viewer, "GET", inside+"/tables", nil); code != 403 {
		t.Fatalf("viewer tables = %d", code)
	}
}

// #2467: ClickHouse's tables and questions are read as PostgreSQL's are; its
// data cannot be changed here.
func TestLookInsideClickHouseReadsOnly(t *testing.T) {
	jobs := &fakeInside{}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	_, env, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "events", "engine": "clickhouse", "version": proto.ClickHouseVersions[0]})
	inside := base + "/services/" + d["id"].(string) + "/inside"
	if code, out := e.do(c, "GET", inside+"/tables", nil); code != 200 {
		t.Fatalf("tables = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", inside+"/query", map[string]any{"sql": "SELECT 1"}); code != 200 {
		t.Fatalf("query = %d %v", code, out)
	}
	jobs.mu.Lock()
	n, last := len(jobs.jobs), jobs.jobs[len(jobs.jobs)-1]
	jobs.mu.Unlock()
	if last.DBQuery.Database.Engine != "clickhouse" || last.DBQuery.Mode != proto.DBQueryRead {
		t.Fatalf("job = %+v", last.DBQuery)
	}
	if code, out := e.do(c, "POST", inside+"/changes", nil); code != 422 {
		t.Fatalf("changes = %d %v", code, out)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(dev, "POST", inside+"/query", map[string]any{"sql": "SELECT 1"}); code != 403 {
		t.Fatalf("developer = %d %v", code, out)
	}
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if len(jobs.jobs) != n {
		t.Fatal("a refused change reached the server")
	}
}

func TestLookInsideRedisRefused(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = &fakeInside{} })
	c, ws := e.admin()
	_, env, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "cache", "engine": "redis", "version": "8"})
	if code, out := e.do(c, "POST", base+"/services/"+d["id"].(string)+"/inside/query", map[string]any{"sql": "SELECT 1"}); code != 422 {
		t.Fatalf("redis = %d %v", code, out)
	}
}
