// Tests for an owner's 15 minutes of changes through the control server: a
// snapshot first and recorded, a database over the limit asks and names its
// newest backup, try and run are each recorded before they run and their
// results never are, and only owners.
package api_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeChanges answers snapshot and change jobs; tooBig makes the database
// over the snapshot limit.
type fakeChanges struct {
	mu     sync.Mutex
	tooBig bool
	lost   error // the snapshot's answer never came
	jobs   []proto.Job
}

func (f *fakeChanges) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs = append(f.jobs, j)
	if j.Kind == proto.JobSnapshot && f.lost != nil {
		return proto.JobResult{}, f.lost
	}
	res := proto.JobResult{ID: j.ID, OK: true, Step: string(j.Kind)}
	switch {
	case j.Kind == proto.JobSnapshot && f.tooBig:
		res.OK, res.TooBig, res.SizeBytes, res.Message = false, true, 12<<30, "too big"
	case j.Kind == proto.JobSnapshot:
		res.Snapshot = &proto.Snapshot{Path: "/var/lib/stackstead/snapshots/x/" + j.Snapshot.DeploymentID + ".dump", Size: 5 << 20, SHA256: "abc", PGVersion: "18.1", TakenAt: time.Now()}
	case j.DBQuery.Mode == proto.DBQueryTry:
		res.DBQuery = &proto.DBQueryResult{Affected: 12, Error: ""}
	case j.DBQuery.Mode == proto.DBQueryRun:
		res.DBQuery = &proto.DBQueryResult{Affected: 12}
	}
	return res, nil
}

func (f *fakeChanges) kinds() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, j := range f.jobs {
		k := string(j.Kind)
		if j.DBQuery != nil {
			k += ":" + j.DBQuery.Mode
		}
		out = append(out, k)
	}
	return out
}

func TestChangesThroughTheServer(t *testing.T) {
	jobs := &fakeChanges{}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(owner, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	changes := base + "/services/" + db + "/inside/changes"

	admin, _ := e.join(owner, ws, "admin@example.com", "admin")
	if code, out := e.do(admin, "POST", changes, nil); code != 403 {
		t.Fatalf("admin start = %d %v", code, out)
	}
	if code, out := e.do(owner, "POST", changes+"/try", map[string]any{"sql": "delete from tasks where id = 1"}); code != 422 {
		t.Fatalf("try before start = %d %v", code, out)
	}
	if len(jobs.kinds()) != 0 {
		t.Fatalf("jobs sent before changes were allowed: %v", jobs.kinds())
	}

	code, out := e.do(owner, "POST", changes, nil)
	if code != 200 || out["until"] == nil {
		t.Fatalf("start = %d %v", code, out)
	}
	var snaps int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from snapshots where database_id = $1 and deployment_id is null`, db).Scan(&snaps)
	if snaps != 1 {
		t.Fatalf("%d snapshots recorded", snaps)
	}
	_, st := e.do(owner, "GET", changes, nil)
	win, _ := st["window"].(map[string]any)
	if win == nil || win["mine"] != true || win["snapshotAt"] == nil || win["openedBy"] != "k@example.com" {
		t.Fatalf("state = %v", st)
	}
	if _, st := e.do(admin, "GET", changes, nil); st["window"].(map[string]any)["mine"] != false {
		t.Fatalf("admin state = %v", st)
	}

	code, out = e.do(owner, "POST", changes+"/try", map[string]any{"sql": "delete from tasks"})
	if code != 200 || out["rowsAffected"] != 12.0 || out["needsTableName"] != true || out["table"] != "tasks" {
		t.Fatalf("try = %d %v", code, out)
	}
	if code, out := e.do(owner, "POST", changes+"/run", map[string]any{"sql": "delete from tasks"}); code != 422 {
		t.Fatalf("run without the name = %d %v", code, out)
	}
	code, out = e.do(owner, "POST", changes+"/run", map[string]any{"sql": "delete from tasks", "tableName": "tasks"})
	if code != 200 || out["rowsAffected"] != 12.0 {
		t.Fatalf("run = %d %v", code, out)
	}
	if code, _ := e.do(owner, "POST", changes+"/ping", nil); code != 204 {
		t.Fatalf("ping = %d", code)
	}
	if got := strings.Join(jobs.kinds(), " "); got != "snapshot dbQuery:stop dbQuery:try dbQuery:run" {
		t.Fatalf("jobs = %s", got)
	}

	// The run had the window's time left (the helper caps it at two minutes).
	jobs.mu.Lock()
	last := jobs.jobs[len(jobs.jobs)-1]
	jobs.mu.Unlock()
	if ms := last.DBQuery.TimeoutMs; ms <= 0 || ms > (15*time.Minute).Milliseconds() {
		t.Fatalf("run timeout = %d ms", ms)
	}

	// End now stops whatever still runs (review of #638, item 3).
	code, out = e.do(owner, "DELETE", changes, nil)
	if code != 200 || out["ref"] != nil {
		t.Fatalf("end = %d %v", code, out)
	}
	if k := jobs.kinds(); k[len(k)-1] != "dbQuery:stop" {
		t.Fatalf("End now sent no stop: %v", k)
	}
	if code, out := e.do(owner, "POST", changes+"/run", map[string]any{"sql": "delete from tasks where id = 2"}); code != 422 {
		t.Fatalf("run after end = %d %v", code, out)
	}

	rows, _ := e.deps.Pool.Query(context.Background(), `select action, summary from activity where action like 'database.changes.%' order by id`)
	var got []string
	for rows.Next() {
		var a, s string
		_ = rows.Scan(&a, &s)
		got = append(got, a+": "+s)
	}
	rows.Close()
	want := []string{
		"database.changes.start: Allowed changes to app-db for 15 minutes, after a snapshot (5 MB).",
		"database.changes.try: Tried a change on app-db (rolled back): delete from tasks",
		"database.changes.run: Changing app-db (tried first): delete from tasks",
		"database.changes.end: Changes to app-db ended: ended by k@example.com. It reads only again.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("activity:\n%s", strings.Join(got, "\n"))
	}
}

func TestChangesTooLargeAsksFirst(t *testing.T) {
	jobs := &fakeChanges{tooBig: true}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(owner, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	changes := base + "/services/" + d["id"].(string) + "/inside/changes"

	code, out := e.do(owner, "POST", changes, nil)
	if code != 200 || out["tooLarge"] != true || out["sizeBytes"] != float64(12<<30) || out["until"] != nil {
		t.Fatalf("start = %d %v", code, out)
	}
	if _, st := e.do(owner, "GET", changes, nil); st["window"] != nil {
		t.Fatalf("opened before the owner said to go on: %v", st)
	}
	code, out = e.do(owner, "POST", changes, map[string]any{"goOnWithoutSnapshot": true})
	if code != 200 || out["until"] == nil {
		t.Fatalf("go on = %d %v", code, out)
	}
	if _, st := e.do(owner, "GET", changes, nil); st["window"].(map[string]any)["tooLargeBytes"] != float64(12<<30) {
		t.Fatalf("state = %v", st)
	}
}

// #1034 re-review: a snapshot whose answer never came may still be running
// on the server, so Stop keeps waiting for it; one never sent does not.
func TestChangesSnapshotWithNoAnswerKeepsStopWaiting(t *testing.T) {
	t.Cleanup(api.SetSnapshotHold(1500 * time.Millisecond))
	jobs := &fakeChanges{lost: fleet.ErrNotConnected}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(owner, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := uuid.MustParse(d["id"].(string))
	changes := base + "/services/" + db.String() + "/inside/changes"
	if code, _ := e.do(owner, "POST", changes, nil); code != 503 {
		t.Fatalf("start with the server away = %d", code)
	}
	if databases.IsSnapshotting(db) {
		t.Fatal("a snapshot never sent still holds Stop")
	}
	jobs.mu.Lock()
	jobs.lost = context.DeadlineExceeded
	jobs.mu.Unlock()
	if code, _ := e.do(owner, "POST", changes, nil); code != 503 {
		t.Fatalf("start with no answer = %d", code)
	}
	if !databases.IsSnapshotting(db) {
		t.Fatal("a snapshot with no answer no longer holds Stop, though the server may still be taking it")
	}
	// And the hold ends: the job's limit plus its margin.
	deadline := time.Now().Add(30 * time.Second)
	for databases.IsSnapshotting(db) {
		if time.Now().After(deadline) {
			t.Fatal("the hold never ended")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
