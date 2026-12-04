// Tests for a major version tried on a copy (databases task 10): the newest
// backup restored into a copy on the version it runs and one on the new
// version, both checked, never the live database; a difference fails it and
// names it; no backup or no room is not a try; both copies removed after.
package backups_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// A target unlike anything the test world runs, so its copy is known.
var to18 = databases.Target{Version: "18", Image: "postgres:18-try", DataPath: "/var/lib/postgresql/try"}

type tryWorld struct {
	*testWorld
	mu      sync.Mutex
	checked []string // the image of each copy checked
	targets []string // the services each check went to
	images  map[string]string
	paths   map[string]string
	after   func(*proto.DBCheck)
}

func check() *proto.DBCheck {
	last := int64(3000)
	return &proto.DBCheck{
		Tables:    []proto.DBCheckTable{{Name: "tasks", Columns: "id integer", Indexes: 1, Rows: 3000, Hash: "aa"}, {Name: "users", Columns: "id integer", Indexes: 1, Rows: 1, Hash: "bb"}},
		Sequences: []proto.DBCheckSeq{{Name: "tasks_id_seq", Last: &last}},
	}
}

func newTryWorld(t *testing.T) *tryWorld {
	t.Helper()
	tw := &tryWorld{testWorld: newTestWorld(t), images: map[string]string{}, paths: map[string]string{}}
	restore := tw.f.answer
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobDBQuery {
			return restore(s, j)
		}
		if j.DBQuery.Mode != proto.DBQueryCheck {
			t.Errorf("a %s job during a try", j.DBQuery.Mode)
		}
		id := uuid.MustParse(j.DBQuery.Database.ServiceID)
		ds, _ := deploys.RunningOf(context.Background(), tw.pool, tw.d.Box, id)
		tw.mu.Lock()
		defer tw.mu.Unlock()
		tw.targets = append(tw.targets, j.DBQuery.Database.ServiceID)
		c := check()
		if ds != nil {
			tw.checked = append(tw.checked, ds.Image)
			tw.images[ds.ID] = ds.Image
			for _, v := range ds.Volumes {
				tw.paths[ds.ID] = v.Path
			}
			if ds.Image == to18.Image && tw.after != nil {
				tw.after(c)
			}
		}
		return proto.JobResult{ID: j.ID, OK: true, DBQuery: &proto.DBQueryResult{Check: c}}, true
	}
	return tw
}

func (tw *tryWorld) try() databases.Rehearsal {
	return tw.d.RehearseUpgrade(context.Background(), tw.ws, tw.db, to18)
}

func (tw *tryWorld) copiesLeft(t *testing.T) int {
	t.Helper()
	var n int
	_ = tw.pool.QueryRow(context.Background(), `select count(*) from services where restore_of = $1`, tw.db).Scan(&n)
	var open int
	_ = tw.pool.QueryRow(context.Background(), `select count(*) from restores where test and state <> 'discarded'`).Scan(&open)
	return n + open
}

func TestTryPassesOnTwoCopies(t *testing.T) {
	tw := newTryWorld(t)
	var liveImage string
	if ds, _ := deploys.RunningOf(context.Background(), tw.pool, tw.d.Box, tw.db); ds != nil {
		liveImage = ds.Image
	}
	res := tw.try()
	if res.State != databases.RunPassed || !res.RowsMatch || !res.QueriesMatch || res.Tables != 2 || len(res.Differences) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if len(tw.checked) != 2 || tw.checked[0] != liveImage || tw.checked[1] != to18.Image {
		t.Fatalf("checked %v, live runs %s", tw.checked, liveImage)
	}
	for _, id := range tw.targets {
		if id == tw.db.String() {
			t.Fatal("the live database was checked")
		}
	}
	for id, img := range tw.images {
		if img == to18.Image && tw.paths[id] != to18.DataPath {
			t.Fatalf("the new version's data is at %s", tw.paths[id])
		}
	}
	if n := tw.copiesLeft(t); n != 0 {
		t.Fatalf("%d copies left", n)
	}
}

func TestTryFailsOnADifference(t *testing.T) {
	tw := newTryWorld(t)
	tw.after = func(c *proto.DBCheck) { c.Tables[0].Rows = 2999 }
	res := tw.try()
	if res.State != databases.RunFailed || res.RowsMatch || strings.Join(res.Differences, "; ") != "table tasks has 2999 rows after the move, 3000 before" {
		t.Fatalf("result = %+v", res)
	}
	if n := tw.copiesLeft(t); n != 0 {
		t.Fatalf("%d copies left", n)
	}
}

func TestTryNeedsABackup(t *testing.T) {
	tw := newTryWorld(t)
	if _, err := tw.pool.Exec(context.Background(), `update backup_runs set status = 'failed' where service_id = $1`, tw.db); err != nil {
		t.Fatal(err)
	}
	res := tw.try()
	if res.State != databases.RunSkipped || !strings.Contains(res.Reason, "has no backup of its database") || len(tw.checked) != 0 {
		t.Fatalf("result = %+v", res)
	}
}

func TestTryNotStartedWithoutRoom(t *testing.T) {
	tw := newTryWorld(t)
	if _, err := tw.pool.Exec(context.Background(), `update servers set name = 'apps-01' where id = $1`, tw.server); err != nil {
		t.Fatal(err)
	}
	restore := tw.f.answer
	n := 0
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore {
			n++
			if n == 2 {
				return proto.JobResult{ID: j.ID, Message: "Not enough room: apps-01 needs 6.0 GB free, has 4.0 GB. Free some space, then try again."}, true
			}
		}
		return restore(s, j)
	}
	res := tw.try()
	if res.State != databases.RunSkipped || res.Reason != "apps-01 needs 6.0 GB free, has 4.0 GB." {
		t.Fatalf("result = %+v", res)
	}
	if n := tw.copiesLeft(t); n != 0 {
		t.Fatalf("%d copies left", n)
	}
}

func TestTryLeftoverCopiesRemoved(t *testing.T) {
	tw := newTryWorld(t)
	ctx := context.Background()
	copyID, restoreID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := tw.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
		select $1, workspace_id, environment_id, kind, 'notes-db-try-old', image, tag, settings, id from services where id = $2`, copyID, tw.db); err != nil {
		t.Fatal(err)
	}
	detail := `{"suffix":"old","server":"` + tw.server.String() + `","rehearsal":true,"members":[{"live":"` + tw.db.String() + `","copy":"` + copyID.String() + `","name":"notes-db","kind":"database","engine":"postgres","parts":["database"],"points":{},"volumes":{}}]}`
	if _, err := tw.pool.Exec(ctx, `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail, created_at, updated_at, test)
		values ($1, $2, $3, $4, $5, '{database}', 'preparing', '{}', $6, $5, $5, true)`, restoreID, tw.ws, tw.db, tw.st, tw.now, []byte(detail)); err != nil {
		t.Fatal(err)
	}
	if res := tw.try(); res.State != databases.RunPassed {
		t.Fatalf("result = %+v", res)
	}
	if n := tw.copiesLeft(t); n != 0 {
		t.Fatalf("%d copies left", n)
	}
}

// #1268: a try whose copy came back without the app's own owners passes on
// its counts, and says so.
func TestTrySaysWhenTheOwnersWereNotKept(t *testing.T) {
	tw := newTryWorld(t)
	restore := tw.f.answer
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		res, ok := restore(s, j)
		if j.Kind == proto.JobBackupRestore && res.Backup != nil {
			res.Backup.Owners, res.Backup.OwnersWhy = proto.OwnersNone, "the dump's table owners could not be read (it was empty)"
		}
		return res, ok
	}
	res := tw.try()
	if res.State != databases.RunPassed || !strings.Contains(res.Reason, "Restored without the app's own owners: the dump's table owners could not be read") {
		t.Fatalf("result = %+v", res)
	}
	if s := databases.RehearsalSummary("notes-db", "18", res); !strings.Contains(s, "Restored without the app's own owners") {
		t.Fatalf("summary = %s", s)
	}
	// The real upgrade would refuse to switch for this: the try says so (#1290).
	if !strings.Contains(res.Reason, "stops before the switch if that copy loses them too") {
		t.Fatalf("reason = %q", res.Reason)
	}
}

// #1290: a try that did not match keeps the owners words in Activity.
func TestTryThatFailsKeepsTheOwnersWords(t *testing.T) {
	tw := newTryWorld(t)
	tw.after = func(c *proto.DBCheck) { c.Tables[0].Rows = 2999 }
	restore := tw.f.answer
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		res, ok := restore(s, j)
		if j.Kind == proto.JobBackupRestore && res.Backup != nil {
			res.Backup.Owners, res.Backup.OwnersWhy = proto.OwnersNone, "the dump's table owners could not be read (it was empty)"
		}
		return res, ok
	}
	res := tw.try()
	if s := databases.RehearsalSummary("notes-db", "18", res); res.State != databases.RunFailed || !strings.Contains(s, "did not match") || !strings.Contains(s, "Restored without the app's own owners") {
		t.Fatalf("summary = %s", s)
	}
}

// #1290: a try whose copy made roles without a login says so.
func TestTrySaysRolesMadeWithoutALogin(t *testing.T) {
	tw := newTryWorld(t)
	restore := tw.f.answer
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		res, ok := restore(s, j)
		if j.Kind == proto.JobBackupRestore && res.Backup != nil {
			res.Backup.Owners, res.Backup.NoLogin = proto.OwnersKept, []string{"reporter"}
		}
		return res, ok
	}
	res := tw.try()
	if res.State != databases.RunPassed || !strings.Contains(res.Reason, "Made without a login") || !strings.Contains(res.Reason, "reporter") {
		t.Fatalf("result = %+v", res)
	}
}
