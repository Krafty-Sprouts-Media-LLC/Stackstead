// Tests for a MariaDB move to a newer line (#96, decision 0020 section 5, as
// the owner decided on 2026-12-07): the database is checked with its parts
// stopped, then stopped itself; its files are copied to a new volume; the
// new line starts on the copy with MARIADB_AUTO_UPGRADE and the line's own
// options; the copy is checked against the database; the database
// switches to the copy, its users sign in (they came with the files), and
// Go back starts the old line on the old volume, untouched. Any failure
// puts the database back on its old volume, running.
package backups_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var mariadb114 = databases.Target{Version: "11.4", Image: "mariadb:11.4", DataPath: "/var/lib/mysql", Engine: "mariadb"}

// mariaWorld is upWorld with notes-db on MariaDB 10.11, and what the fake
// server saw of the copy.
type mariaWorld struct {
	*upWorld
	copySpec  proto.DesiredService
	dbRanCopy bool // the database ran while its files were copied
	appsRan   bool // notes ran while the database was checked
}

func newMariaWorld(t *testing.T) *mariaWorld {
	t.Helper()
	u := newUpWorld(t)
	ctx := context.Background()
	if _, err := u.pool.Exec(ctx, `update services set image = 'mariadb', tag = '10.11', live_image = 'mariadb', live_tag = '10.11',
		settings = '{"volumes":[{"name":"db-notes-db","path":"/var/lib/mysql"}],"database":{"engine":"mariadb","version":"10.11"}}',
		live_settings = '{"volumes":[{"name":"db-notes-db","path":"/var/lib/mysql"}],"database":{"engine":"mariadb","version":"10.11"}}'
		where id = $1`, u.db); err != nil {
		t.Fatal(err)
	}
	ds, _ := deploys.RunningOf(ctx, u.pool, u.d.Box, u.db)
	ds.Image = "mariadb:10.11"
	ds.Volumes = []proto.Mount{{Volume: "e1_db-notes-db", Path: "/var/lib/mysql"}}
	ds.Command = databases.MySQLCommand("mariadb", "10.11", 512<<20)
	ds.MemoryBytes = 512 << 20
	u.oldVol = ds.Volumes[0].Volume
	if err := deploys.SaveRunning(ctx, u.pool, u.d.Box, u.ws, u.db, *ds); err != nil {
		t.Fatal(err)
	}
	m := &mariaWorld{upWorld: u}
	inner := u.f.answer
	u.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		a, _ := u.d.Actual(u.server)
		switch {
		case j.Kind == proto.JobDBMove && (j.DBMove.CleanStop || j.DBMove.Release):
			step := "clean-stop"
			if j.DBMove.Release {
				step = "release"
			}
			u.mu.Lock()
			defer u.mu.Unlock()
			u.steps = append(u.steps, step)
			if msg, bad := u.fail[step]; bad {
				return proto.JobResult{ID: j.ID, Message: msg}, true
			}
			return proto.JobResult{ID: j.ID, OK: true}, true
		case j.Kind == proto.JobDBMove && j.DBMove.Volume != nil:
			v := j.DBMove.Volume
			if v.From != u.oldVol || v.Image != "mariadb:10.11" || !strings.HasPrefix(v.To, "e1_db-notes-db-mariadb11-4-") && !strings.Contains(v.To, "db-notes-db-mariadb11-4-") {
				t.Errorf("volume copy %+v", v)
			}
			step := "room"
			if !j.DBMove.RoomOnly {
				step = "copy"
				if runs(a, u.db) {
					m.dbRanCopy = true
				}
			}
			u.mu.Lock()
			defer u.mu.Unlock()
			u.steps = append(u.steps, step)
			if msg, bad := u.fail[step]; bad {
				return proto.JobResult{ID: j.ID, Message: msg}, true
			}
			return proto.JobResult{ID: j.ID, OK: true}, true
		case j.Kind == proto.JobDBQuery && j.DBQuery.Database.ServiceID == u.db.String():
			if runs(a, u.notes) {
				m.appsRan = true
			}
		case j.Kind == proto.JobDBQuery:
			id := uuid.MustParse(j.DBQuery.Database.ServiceID)
			c, _ := deploys.RunningOf(context.Background(), u.pool, u.d.Box, id)
			if c != nil {
				m.copySpec = *c
			}
		}
		return inner(s, j)
	}
	return m
}

func (m *mariaWorld) upgrade(t *testing.T) databases.UpgradeResult {
	t.Helper()
	return m.d.UpgradeDatabase(context.Background(), m.ws, m.db, mariadb114, uuid.Must(uuid.NewV7()), m.users,
		func(step int, _ databases.UpgradeDetail) { m.done = append(m.done, step) })
}

func TestMariaDBMoveSwitchesToTheCopy(t *testing.T) {
	m := newMariaWorld(t)
	res := m.upgrade(t)
	if res.State != databases.RunPassed || res.Tables != 2 {
		t.Fatalf("result = %+v", res)
	}
	if got := strings.Join(m.steps, ", "); got != "room, check-old, clean-stop, copy, check-new" {
		t.Fatalf("steps = %s", got)
	}
	if fmt.Sprint(m.done) != "[1 2 3 4]" {
		t.Fatalf("steps done = %v", m.done)
	}
	if m.dbRanCopy || m.appsRan {
		t.Fatalf("the database ran during the copy: %v; notes ran during the check: %v", m.dbRanCopy, m.appsRan)
	}
	c := m.copySpec
	if c.Image != "mariadb:11.4" || c.Env["MARIADB_AUTO_UPGRADE"] != "1" || !slices.Equal(c.Command, databases.MySQLCommand("mariadb", "11.4", 512<<20)) ||
		len(c.Volumes) != 1 || c.Volumes[0].Volume != res.Detail.NewOnServer || c.Volumes[0].Path != "/var/lib/mysql" {
		t.Fatalf("the copy ran %+v", c)
	}
	image, vol, path, version, setting, paused := m.state(t)
	if image != "mariadb:11.4" || vol != res.Detail.NewOnServer || vol == m.oldVol || path != "/var/lib/mysql" || version != "11.4" ||
		setting != res.Detail.NewVolume || !strings.HasPrefix(setting, "db-notes-db-mariadb11-4-") || paused {
		t.Fatalf("after: %s %s %s %s %s paused %v", image, vol, path, version, setting, paused)
	}
	ds, _ := deploys.RunningOf(context.Background(), m.pool, m.d.Box, m.db)
	if !slices.Equal(ds.Command, databases.MySQLCommand("mariadb", "11.4", 512<<20)) || ds.Env["MARIADB_AUTO_UPGRADE"] != "" {
		t.Fatalf("the database runs %v %v", ds.Command, ds.Env)
	}
	var dbPaused bool
	_ = m.pool.QueryRow(context.Background(), `select coalesce((live_settings->>'paused')::boolean, false) from services where id = $1`, m.db).Scan(&dbPaused)
	if dbPaused {
		t.Fatal("the database is still held stopped")
	}
	if strings.Join(m.users.calls, ",") != "prove" {
		t.Fatalf("users = %v, want only the proof: they came with the files", m.users.calls)
	}
	d := res.Detail
	if d.Engine != "mariadb" || d.OldImage != "mariadb:10.11" || d.OldOnServer != m.oldVol || d.OldVersion != "10.11" || d.AppNames[0] != "notes" ||
		!strings.Contains(d.Safety, "old ones kept") {
		t.Fatalf("detail = %+v", d)
	}
	if s := databases.UpgradeSummary("notes-db", "10.11", "11.4", res); !strings.HasPrefix(s, "Upgraded notes-db to MariaDB 11.4: the same rows in all 2 tables") {
		t.Fatalf("summary = %s", s)
	}

	// Go back: the old line on the old volume, notes running, no user made.
	m.users.calls = nil
	if err := m.d.GoBack(context.Background(), m.ws, m.db, d, m.users); err != nil {
		t.Fatal(err)
	}
	image, vol, path, version, setting, paused = m.state(t)
	if image != "mariadb:10.11" || vol != m.oldVol || path != "/var/lib/mysql" || version != "10.11" || setting != "db-notes-db" || paused {
		t.Fatalf("after going back: %s %s %s %s %s paused %v", image, vol, path, version, setting, paused)
	}
	ds, _ = deploys.RunningOf(context.Background(), m.pool, m.d.Box, m.db)
	if !slices.Equal(ds.Command, databases.MySQLCommand("mariadb", "10.11", 512<<20)) {
		t.Fatalf("after going back the database runs %v", ds.Command)
	}
	if strings.Join(m.users.calls, ",") != "prove" {
		t.Fatalf("users = %v", m.users.calls)
	}
	// Going back lets go of a hold its clean stop may have left (review of #1557).
	if got := m.steps[len(m.steps)-1]; got != "release" && !strings.Contains(strings.Join(m.steps, ";"), "release") {
		t.Fatalf("going back sent no release: %v", m.steps)
	}
}

// #1507 review: a sign-in that fails after the parts started on the new line
// leaves the move standing, with the new volume kept and the failure said.
func TestMariaDBMoveAfterThePartsStartedStands(t *testing.T) {
	m := newMariaWorld(t)
	m.users.proveErr = fmt.Errorf("notes_web could not sign in")
	res := m.upgrade(t)
	if res.State != databases.RunPassed || !res.Detail.Started || !strings.Contains(res.Warning, "could not sign in") {
		t.Fatalf("result = %+v", res)
	}
	image, vol, _, version, _, paused := m.state(t)
	if image != "mariadb:11.4" || vol != res.Detail.NewOnServer || version != "11.4" || paused {
		t.Fatalf("after: %s %s %s paused %v", image, vol, version, paused)
	}
	if strings.Contains(strings.Join(m.steps, ";"), "remove ") {
		t.Fatalf("a volume was removed: %v", m.steps)
	}
}

// Any failure puts the database back on its old volume and line, running,
// with notes started, and names the step.
func TestMariaDBMoveFailureGoesBack(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(m *mariaWorld)
		step  int
		words string
	}{
		{"the old check", func(m *mariaWorld) { m.fail["check-old"] = "the server is busy" }, 1, "could not check notes-db on MariaDB 10.11"},
		{"the copy", func(m *mariaWorld) { m.fail["copy"] = "Could not copy the database's files: no space left on device." }, 2, "no space left"},
		// #1510 item 4: a stop that is not clean copies nothing, and an old
		// helper is told to update.
		{"the clean stop", func(m *mariaWorld) {
			m.fail["clean-stop"] = "MariaDB did not shut down cleanly (its log does not say it shut down completely), so its files were not copied"
		}, 2, "did not shut down cleanly"},
		{"an old helper", func(m *mariaWorld) { m.fail["clean-stop"] = "Only a PostgreSQL database can be moved." }, 2, "Update the helper on this server first"},
		{"the checks", func(m *mariaWorld) { m.differ = true }, 4, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := newMariaWorld(t)
			c.setup(m)
			res := m.upgrade(t)
			if res.State != databases.RunFailed || res.Step != c.step || !strings.Contains(res.Reason, c.words) {
				t.Fatalf("result = %+v", res)
			}
			image, vol, _, version, setting, paused := m.state(t)
			if image != "mariadb:10.11" || vol != m.oldVol || version != "10.11" || setting != "db-notes-db" || paused {
				t.Fatalf("after a failure: %s %s %s %s paused %v", image, vol, version, setting, paused)
			}
			var dbPaused bool
			_ = m.pool.QueryRow(context.Background(), `select coalesce((live_settings->>'paused')::boolean, false) from services where id = $1`, m.db).Scan(&dbPaused)
			if dbPaused {
				t.Fatal("the database is still held stopped")
			}
			if c.step > 1 && !strings.Contains(strings.Join(m.steps, ";"), "remove "+res.Detail.NewOnServer) {
				t.Fatalf("the new volume was not removed: %v", m.steps)
			}
			var copies int
			_ = m.pool.QueryRow(context.Background(), `select count(*) from services where restore_of = $1`, m.db).Scan(&copies)
			if copies != 0 {
				t.Fatalf("%d copies left", copies)
			}
			if s := databases.UpgradeSummary("notes-db", "10.11", "11.4", res); !strings.Contains(s, "notes-db is back on MariaDB 10.11, on its old data, and notes started again") ||
				!strings.Contains(s, databases.MariaDBMoveSteps[c.step]) {
				t.Fatalf("summary = %s", s)
			}
		})
	}
}

// #1510 item 4: a failure after the clean stop lets the helper's hold go,
// so the database runs again though nothing failed in the stop itself.
func TestMariaDBMoveFailureAfterTheCleanStopReleasesIt(t *testing.T) {
	m := newMariaWorld(t)
	m.fail["copy"] = "Could not copy the database's files: no space left on device."
	res := m.upgrade(t)
	if res.State != databases.RunFailed || res.Step != 2 {
		t.Fatalf("result = %+v", res)
	}
	if got := strings.Join(m.steps, ";"); !strings.Contains(got, "clean-stop;copy") || !strings.Contains(got, "release") {
		t.Fatalf("steps = %s", got)
	}
}

// Review of #1557: a clean stop that failed (or whose answer was lost)
// still has its hold let go, as it may have held the database after all.
func TestMariaDBMoveFailedCleanStopReleasesToo(t *testing.T) {
	m := newMariaWorld(t)
	m.fail["clean-stop"] = "Could not stop the database: the connection dropped"
	res := m.upgrade(t)
	if res.State != databases.RunFailed || res.Step != 2 {
		t.Fatalf("result = %+v", res)
	}
	if got := strings.Join(m.steps, ";"); !strings.Contains(got, "clean-stop") || !strings.Contains(got, "release") {
		t.Fatalf("steps = %s", got)
	}
}
