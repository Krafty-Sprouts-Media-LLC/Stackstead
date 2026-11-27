// Named moments (Phase 9 point-in-time, task 4): a moment is stored only
// after the WAL file it is in was confirmed sent; past the wait it fails
// with the reason and stores nothing; names are unique per database and
// stackstead- names are Stackstead's own; reachable for 7 days, then shown
// as no longer reachable for a day, then gone.
package backups_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const momentFile = "000000010000000000000005"

// momentHelper answers naming a moment: a restore point in momentFile, at at.
type momentHelper struct {
	mu   sync.Mutex
	jobs []proto.DBQueryJob
	at   time.Time
}

func (x *sched) answerMoments(at time.Time) *momentHelper {
	m := &momentHelper{at: at}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobDBQuery || j.DBQuery == nil || j.DBQuery.Mode != proto.DBQueryMoment {
			return proto.JobResult{}, false
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.jobs = append(m.jobs, *j.DBQuery)
		return proto.JobResult{ID: j.ID, OK: true, DBQuery: &proto.DBQueryResult{Moment: &proto.DBMoment{LSN: "0/5000028", WALFile: momentFile, At: m.at}}}, true
	}
	return m
}

// momentWorld is a sending database with a base backup, its helper ready to
// name moments, and short waits.
func momentWorld(t *testing.T) (*sched, uuid.UUID, backups.Generation, *momentHelper) {
	t.Helper()
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	m := x.answerMoments(at(14, 30))
	backups.SetMomentPoll(20 * time.Millisecond)
	wait := backups.MomentWait
	backups.MomentWait = 3 * time.Second
	t.Cleanup(func() { backups.MomentWait = wait; backups.SetMomentPoll(time.Second) })
	return x, db, g, m
}

// sends has the helper say it sent file, after a little while.
func (x *sched) sends(db uuid.UUID, g backups.Generation, after time.Duration, file string) {
	time.Sleep(after)
	x.d.WALReport(context.Background(), x.server, proto.Actual{WAL: []proto.WALState{{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix,
		LastSentFile: file, LastSentAt: at(14, 30), LastOKAt: at(14, 30)}}})
}

func (x *sched) moments(t *testing.T, db uuid.UUID) []backups.Moment {
	t.Helper()
	list, err := backups.Moments(context.Background(), x.pool, x.ws, db, x.getNow())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestMomentStoredOnlyAfterItsChangesAreSent(t *testing.T) {
	x, db, g, m := momentWorld(t)
	var before []backups.Moment
	done := make(chan struct{})
	go func() {
		defer close(done)
		// An earlier file confirmed: not yet.
		x.sends(db, g, 100*time.Millisecond, "000000010000000000000004")
		time.Sleep(100 * time.Millisecond)
		before, _ = backups.Moments(context.Background(), x.pool, x.ws, db, x.getNow())
		x.sends(db, g, 0, momentFile)
	}()
	if _, err := x.exec(t, developer, "database.moment.name", map[string]any{"databaseId": db, "name": "Before the import"}); err != nil {
		t.Fatal(err)
	}
	<-done
	if len(before) != 0 {
		t.Fatalf("stored before it was sent: %+v", before)
	}
	list := x.moments(t, db)
	if len(list) != 1 {
		t.Fatalf("moments = %+v", list)
	}
	mo := list[0]
	if mo.Name != "Before the import" || !mo.At.Equal(at(14, 30)) || mo.By != developer.Label || mo.Automatic || !mo.Reachable ||
		!mo.ReachableUntil.Equal(at(14, 30).Add(7*24*time.Hour)) || mo.GenerationID != g.ID || mo.LSN != "0/5000028" {
		t.Fatalf("moment = %+v", mo)
	}
	// The database was given Stackstead's own name for it, never the
	// person's words.
	if len(m.jobs) != 1 || m.jobs[0].Point != "stackstead-"+mo.ID.String() || strings.Contains(m.jobs[0].Point, "import") || m.jobs[0].SQL != "" ||
		m.jobs[0].Database.ServiceID != db.String() {
		t.Fatalf("jobs = %+v", m.jobs)
	}
	var n int
	_ = x.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and summary like 'Named the moment “Before the import” of orders-db, at 17 Nov 14:30:00 UTC'`, x.ws).Scan(&n)
	if n != 1 {
		t.Fatalf("activity entries = %d", n)
	}
}

func TestMomentNotSentInTimeStoresNothing(t *testing.T) {
	x, db, g, _ := momentWorld(t)
	backups.MomentWait = 300 * time.Millisecond
	x.d.WALReport(context.Background(), x.server, proto.Actual{WAL: []proto.WALState{{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix,
		LastSentFile: "000000010000000000000004", LastError: "The storage refused the upload: access denied.", LastErrorAt: at(14, 29)}}})
	_, err := x.exec(t, developer, "database.moment.name", map[string]any{"databaseId": db, "name": "Before the import"})
	if err == nil || !strings.Contains(err.Error(), "not confirmed sent in time, so the moment was not named") ||
		!strings.Contains(err.Error(), "The last send failed: The storage refused the upload: access denied.") {
		t.Fatalf("err = %v", err)
	}
	if list := x.moments(t, db); len(list) != 0 {
		t.Fatalf("stored: %+v", list)
	}
	var n int
	_ = x.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and summary like 'Named the moment%'`, x.ws).Scan(&n)
	if n != 0 {
		t.Fatalf("activity entries = %d", n)
	}
}

func TestMomentNames(t *testing.T) {
	x, db, g, _ := momentWorld(t)
	go x.sends(db, g, 100*time.Millisecond, momentFile)
	if _, err := x.exec(t, developer, "database.moment.name", map[string]any{"databaseId": db, "name": "  Before the import "}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		a    actions.Actor
		name string
		want string
	}{
		{developer, "before THE import", "already has a moment named “before THE import”"},
		{developer, "stackstead-mine", "kept for Stackstead's own"},
		{developer, "Stackstead-Mine", "kept for Stackstead's own"},
		{developer, "   ", "Give the moment a name"},
		{developer, strings.Repeat("x", 61), "at most 60 characters"},
		{developer, "two\nlines", "line breaks"},
		{viewer, "Viewers cannot", ""},
	} {
		if _, err := x.exec(t, c.a, "database.moment.name", map[string]any{"databaseId": db, "name": c.name}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%q: err = %v", c.name, err)
		}
	}
	if list := x.moments(t, db); len(list) != 1 || list[0].Name != "Before the import" {
		t.Fatalf("moments = %+v", list)
	}

	// Stackstead's own are made unique, and say who.
	for range 2 {
		go x.sends(db, g, 50*time.Millisecond, momentFile)
		if _, err := x.d.NameMoment(context.Background(), x.pool, actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead"}, x.ws, db, "Before deploy v2", true); err != nil {
			t.Fatal(err)
		}
	}
	list := x.moments(t, db)
	if len(list) != 3 || !list[0].Automatic || list[0].By != "Stackstead" {
		t.Fatalf("moments = %+v", list)
	}
	names := map[string]bool{}
	for _, m := range list {
		names[m.Name] = true
	}
	if !names["Before deploy v2"] || !names["Before deploy v2 (2)"] {
		t.Fatalf("names = %v", names)
	}
}

func TestMomentNeedsChangesKeptAndABaseBackup(t *testing.T) {
	x := newSched(t)
	x.answerMoments(at(14, 30))
	plain := x.database(t, "plain-db")
	if _, err := x.exec(t, developer, "database.moment.name", map[string]any{"databaseId": plain, "name": "x"}); err == nil ||
		!strings.Contains(err.Error(), "does not keep every change") {
		t.Fatalf("not archiving: %v", err)
	}
	db, _ := x.sendingDatabase(t)
	if _, err := x.exec(t, developer, "database.moment.name", map[string]any{"databaseId": db, "name": "x"}); err == nil ||
		!strings.Contains(err.Error(), "until its first base backup, tonight") {
		t.Fatalf("before a base backup: %v", err)
	}
}

func TestMomentReachableForSevenDaysThenGone(t *testing.T) {
	x, db, g, _ := momentWorld(t)
	go x.sends(db, g, 100*time.Millisecond, momentFile)
	if _, err := x.exec(t, developer, "database.moment.name", map[string]any{"databaseId": db, "name": "Before the import"}); err != nil {
		t.Fatal(err)
	}
	// Six days on: reachable.
	x.setNow(day(23, 14, 0))
	if l := x.moments(t, db); len(l) != 1 || !l[0].Reachable {
		t.Fatalf("after 6 days = %+v", l)
	}
	// Past 7 days: no longer reachable, still listed for a day.
	x.setNow(day(24, 15, 0))
	if l := x.moments(t, db); len(l) != 1 || l[0].Reachable {
		t.Fatalf("after 7 days = %+v", l)
	}
	// A day after that: gone, and removed.
	x.tick(t, day(25, 15, 0))
	if l := x.moments(t, db); len(l) != 0 {
		t.Fatalf("after 8 days = %+v", l)
	}
	var n int
	_ = x.pool.QueryRow(context.Background(), `select count(*) from pitr_moments`).Scan(&n)
	if n != 0 {
		t.Fatalf("rows = %d", n)
	}
}
