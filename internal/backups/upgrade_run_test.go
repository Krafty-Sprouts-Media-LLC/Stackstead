// Tests for the real upgrade (databases task 11): the steps in order with
// the parts stopped around the move; the database on the new volume and
// version after, its users made and proved; any step that fails puts it
// back on its untouched old volume, starts the parts and names the step
// (Review Focus 4); no room means nothing stops; going back.
package backups_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var pg18 = databases.Target{Version: "18", Image: "postgres:18", DataPath: "/var/lib/postgresql"}

type fakeUsers struct {
	mu        sync.Mutex
	calls     []string
	remakeErr error
	proveErr  error
}

func (f *fakeUsers) RemakeUsers(context.Context, uuid.UUID, uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "remake")
	return f.remakeErr
}

func (f *fakeUsers) ProveUsers(context.Context, uuid.UUID, uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "prove")
	return f.proveErr
}

type upWorld struct {
	*restoreWorld
	mu     sync.Mutex
	steps  []string
	users  *fakeUsers
	fail   map[string]string // a job kind (or "check-new") that fails, with its message
	differ bool
	// noOwners has the move bring the tables over without their owners (#1268).
	noOwners bool
	// noLogin are roles the move made without a login (#1290).
	noLogin []string
	oldVol  string
	done    []int // the steps reported done
}

func newUpWorld(t *testing.T) *upWorld {
	t.Helper()
	r := newRestoreWorld(t)
	ctx := context.Background()
	u := &upWorld{restoreWorld: r, users: &fakeUsers{}, fail: map[string]string{}}
	// notes-db runs PostgreSQL 17 on its pgdata volume; notes is deployed.
	if _, err := r.pool.Exec(ctx, `update services set tag = '17', live_image = 'postgres', live_tag = '17',
		settings = '{"volumes":[{"name":"pgdata","path":"/var/lib/postgresql/data"}],"database":{"engine":"postgres","version":"17","user":"notes","dbName":"notes"}}',
		live_settings = '{"volumes":[{"name":"pgdata","path":"/var/lib/postgresql/data"}],"database":{"engine":"postgres","version":"17","user":"notes","dbName":"notes"}}'
		where id = $1`, r.db); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `update services set live_image = image, live_tag = tag, live_settings = settings where id = $1`, r.notes); err != nil {
		t.Fatal(err)
	}
	ds, _ := deploys.RunningOf(ctx, r.pool, r.d.Box, r.db)
	ds.Image = "postgres:17"
	u.oldVol = ds.Volumes[0].Volume
	if err := deploys.SaveRunning(ctx, r.pool, r.d.Box, r.ws, r.db, *ds); err != nil {
		t.Fatal(err)
	}
	// The server runs what it is told: each service with a running spec and
	// not held stopped, with that spec's image.
	r.d.Actual = func(uuid.UUID) (proto.Actual, bool) {
		var a proto.Actual
		rows, _ := r.pool.Query(context.Background(), `select id from services where running_spec is not null
			and not coalesce((live_settings->>'paused')::boolean, false)`)
		var ids []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			ds, _ := deploys.RunningOf(context.Background(), r.pool, r.d.Box, id)
			if ds == nil {
				continue
			}
			a.Services = append(a.Services, proto.ActualService{ID: id.String(), Containers: []proto.ContainerState{{Name: ds.Name, ServiceID: id.String(), Image: ds.Image, State: "running"}}})
		}
		return a, true
	}
	r.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		u.mu.Lock()
		defer u.mu.Unlock()
		ok := proto.JobResult{ID: j.ID, OK: true}
		step := string(j.Kind)
		switch j.Kind {
		case proto.JobDBMove:
			if j.DBMove.RoomOnly {
				step = "room"
			} else if j.DBMove.From.ServiceID != r.db.String() || j.DBMove.Into.ServiceID == r.db.String() {
				t.Errorf("move %+v", j.DBMove)
			} else if u.noOwners {
				ok.Backup = &proto.BackupResult{Owners: proto.OwnersNone, OwnersWhy: "the app's own roles could not be made (permission denied to create role)"}
			} else if u.noLogin != nil {
				ok.Backup = &proto.BackupResult{Owners: proto.OwnersKept, NoLogin: u.noLogin}
			}
		case proto.JobSnapshot:
			ok.Snapshot = &proto.Snapshot{Path: "/var/lib/stackstead/snapshots/x.dump", Size: 10, SHA256: "ab", PGVersion: "17"}
			// The parts are stopped by now.
			if a, _ := r.d.Actual(r.server); runs(a, r.notes) {
				t.Error("the snapshot was taken while notes ran")
			}
		case proto.JobDBQuery:
			c := check()
			if j.DBQuery.Database.ServiceID == r.db.String() {
				step = "check-old"
			} else {
				step = "check-new"
				if u.differ {
					c.Tables[0].Rows = 1
				}
			}
			ok.DBQuery = &proto.DBQueryResult{Check: c}
		case proto.JobVolumeRemove:
			step = "remove " + strings.Join(j.Backup.Volumes, ",")
		default:
			return proto.JobResult{}, false
		}
		u.steps = append(u.steps, step)
		if msg, bad := u.fail[step]; bad {
			return proto.JobResult{ID: j.ID, Message: msg}, true
		}
		return ok, true
	}
	return u
}

func (u *upWorld) upgrade(t *testing.T) databases.UpgradeResult {
	t.Helper()
	return u.d.UpgradeDatabase(context.Background(), u.ws, u.db, pg18, uuid.Must(uuid.NewV7()), u.users,
		func(step int, _ databases.UpgradeDetail) { u.done = append(u.done, step) })
}

// state is what the database runs and holds now.
func (u *upWorld) state(t *testing.T) (image, volume, path, version, settingsVolume string, notesPaused bool) {
	t.Helper()
	ctx := context.Background()
	ds, _ := deploys.RunningOf(ctx, u.pool, u.d.Box, u.db)
	_ = u.pool.QueryRow(ctx, `select settings->'database'->>'version', settings->'volumes'->0->>'name' from services where id = $1`, u.db).Scan(&version, &settingsVolume)
	_ = u.pool.QueryRow(ctx, `select coalesce((live_settings->>'paused')::boolean, false) from services where id = $1`, u.notes).Scan(&notesPaused)
	return ds.Image, ds.Volumes[0].Volume, ds.Volumes[0].Path, version, settingsVolume, notesPaused
}

func TestUpgradeSwitchesToTheNewVersion(t *testing.T) {
	u := newUpWorld(t)
	res := u.upgrade(t)
	if res.State != databases.RunPassed || res.Tables != 2 {
		t.Fatalf("result = %+v", res)
	}
	if got := strings.Join(u.steps, ", "); got != "room, snapshot, dbMove, check-old, check-new" {
		t.Fatalf("steps = %s", got)
	}
	if fmt.Sprint(u.done) != "[1 2 3 4]" {
		t.Fatalf("steps done = %v", u.done)
	}
	image, vol, path, version, setting, paused := u.state(t)
	if image != "postgres:18" || vol != res.Detail.NewOnServer || vol == u.oldVol || path != "/var/lib/postgresql" || version != "18" ||
		setting != res.Detail.NewVolume || !strings.HasPrefix(setting, "pgdata-pg18-") || paused {
		t.Fatalf("after: %s %s %s %s %s paused %v", image, vol, path, version, setting, paused)
	}
	if strings.Join(u.users.calls, ",") != "remake,prove" {
		t.Fatalf("users = %v", u.users.calls)
	}
	d := res.Detail
	if d.OldImage != "postgres:17" || d.OldOnServer != u.oldVol || d.OldVolume != "pgdata" || len(d.AppNames) != 1 || d.AppNames[0] != "notes" ||
		!strings.Contains(d.Safety, "snapshot") {
		t.Fatalf("detail = %+v", d)
	}
	var copies int
	_ = u.pool.QueryRow(context.Background(), `select count(*) from services where restore_of = $1`, u.db).Scan(&copies)
	if copies != 0 {
		t.Fatalf("%d copies left", copies)
	}

	// Go back: the old volume and version, the users made, notes running.
	u.users.calls = nil
	if err := u.d.GoBack(context.Background(), u.ws, u.db, d, u.users); err != nil {
		t.Fatal(err)
	}
	image, vol, path, version, setting, paused = u.state(t)
	if image != "postgres:17" || vol != u.oldVol || path != "/var/lib/postgresql/data" || version != "17" || setting != "pgdata" || paused {
		t.Fatalf("after going back: %s %s %s %s %s paused %v", image, vol, path, version, setting, paused)
	}
	if strings.Join(u.users.calls, ",") != "remake,prove" {
		t.Fatalf("users = %v", u.users.calls)
	}
}

// Review Focus 4: a failure at the move or the checks goes back to the
// untouched old volume, starts the parts, and names the step.
func TestUpgradeFailureGoesBack(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(u *upWorld)
		step  int
		words string
	}{
		{"the move", func(u *upWorld) {
			u.fail["dbMove"] = "The new version did not take the dump, so nothing was restored: ERROR: x."
		}, 3, "did not take the dump"},
		// #1268: an upgrade that would leave the app's tables without their
		// own owners stops before the switch, saying so.
		{"the owners", func(u *upWorld) { u.noOwners = true }, 3, "the tables would lose their own owners (the app's own roles could not be made"},
		{"the checks", func(u *upWorld) { u.differ = true }, 4, ""},
		{"the new check", func(u *upWorld) { u.fail["check-new"] = "the server is busy" }, 4, "could not check it on PostgreSQL 18"},
		{"the users", func(u *upWorld) { u.users.remakeErr = errors.New("notes_web could not be made again: refused") }, 5, "notes_web could not be made again"},
		{"the snapshot", func(u *upWorld) { u.fail["snapshot"] = "The disk on this server is full." }, 1, "the snapshot failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := newUpWorld(t)
			c.setup(u)
			res := u.upgrade(t)
			if res.State != databases.RunFailed || res.Step != c.step || !strings.Contains(res.Reason, c.words) {
				t.Fatalf("result = %+v", res)
			}
			if len(u.done) != c.step-1 {
				t.Fatalf("steps done before step %d failed = %v", c.step, u.done)
			}
			if c.name == "the checks" && (len(res.Differences) == 0 || !strings.Contains(res.Differences[0], "table tasks has 1 rows after the move")) {
				t.Fatalf("differences = %v", res.Differences)
			}
			image, vol, _, version, setting, paused := u.state(t)
			if image != "postgres:17" || vol != u.oldVol || version != "17" || setting != "pgdata" || paused {
				t.Fatalf("after a failure: %s %s %s %s paused %v", image, vol, version, setting, paused)
			}
			if c.step > 1 && !strings.Contains(strings.Join(u.steps, ";"), "remove "+res.Detail.NewOnServer) {
				t.Fatalf("the new volume was not removed: %v", u.steps)
			}
			var copies int
			_ = u.pool.QueryRow(context.Background(), `select count(*) from services where restore_of = $1`, u.db).Scan(&copies)
			if copies != 0 {
				t.Fatalf("%d copies left", copies)
			}
			if summary := databases.UpgradeSummary("notes-db", "17", "18", res); !strings.Contains(summary, "notes-db is back on PostgreSQL 17, on its old data, and notes started again") ||
				!strings.Contains(summary, databases.UpgradeSteps[c.step]) {
				t.Fatalf("summary = %s", summary)
			}
		})
	}
}

// #1507 review: once the parts started on the new version they may have
// written to it, so a failure after that (here the sign-in proof) does not go
// back on its own or remove the new volume: the upgrade stands, says what went
// wrong, and Go back stays the owner's.
func TestUpgradeAfterThePartsStartedStands(t *testing.T) {
	u := newUpWorld(t)
	u.users.proveErr = errors.New("notes_web could not sign in")
	res := u.upgrade(t)
	if res.State != databases.RunPassed || !res.Detail.Started || !strings.Contains(res.Warning, "could not sign in") {
		t.Fatalf("result = %+v", res)
	}
	image, vol, _, version, _, paused := u.state(t)
	if image != "postgres:18" || vol != res.Detail.NewOnServer || version != "18" || paused {
		t.Fatalf("after: %s %s %s paused %v", image, vol, version, paused)
	}
	if strings.Contains(strings.Join(u.steps, ";"), "remove ") {
		t.Fatalf("a volume was removed: %v", u.steps)
	}
	s := databases.UpgradeSummary("notes-db", "17", "18", res)
	if !strings.Contains(s, "but at the end notes_web could not sign in. It stays on PostgreSQL 18") || !strings.Contains(s, "Go back is open") || strings.Contains(s, "back on PostgreSQL 17") {
		t.Fatalf("summary = %s", s)
	}
}

func TestUpgradeWithoutRoomStopsNothing(t *testing.T) {
	u := newUpWorld(t)
	if _, err := u.pool.Exec(context.Background(), `update servers set name = 'apps-01' where id = $1`, u.server); err != nil {
		t.Fatal(err)
	}
	u.fail["room"] = "Not enough room: apps-01 needs 6.0 GB free, has 4.0 GB. Free some space, then try again."
	res := u.upgrade(t)
	if res.State != databases.RunSkipped || res.Reason != "apps-01 needs 6.0 GB free, has 4.0 GB." || strings.Join(u.steps, ",") != "room" {
		t.Fatalf("result = %+v, steps %v", res, u.steps)
	}
	if _, _, _, version, _, paused := u.state(t); version != "17" || paused {
		t.Fatal("something changed")
	}
}

func runs(a proto.Actual, id uuid.UUID) bool {
	for _, s := range a.Services {
		if s.ID == id.String() && len(s.Containers) > 0 {
			return true
		}
	}
	return false
}

// A database that keeps every change starts a new timeline on the data an
// upgrade switches it to, and again on Back, so no two histories share a
// spool folder or a generation (Phase 9 point-in-time, task 2).
func TestUpgradeSwitchGivesANewTimeline(t *testing.T) {
	u := newUpWorld(t)
	ctx := context.Background()
	cmd, _ := json.Marshal(databases.ArchiveCommand("0a1"))
	if _, err := u.pool.Exec(ctx, `update services set
		settings = jsonb_set(settings, '{command}', $2::jsonb) || jsonb_build_object('database', settings->'database' || '{"archive":true,"statements":true,"timeline":"0a1"}'),
		live_settings = jsonb_set(live_settings, '{command}', $2::jsonb) || jsonb_build_object('database', live_settings->'database' || '{"archive":true,"statements":true,"timeline":"0a1"}')
		where id = $1`, u.db, cmd); err != nil {
		t.Fatal(err)
	}
	ds, _ := deploys.RunningOf(ctx, u.pool, u.d.Box, u.db)
	ds.Command = databases.ArchiveCommand("0a1")
	if err := deploys.SaveRunning(ctx, u.pool, u.d.Box, u.ws, u.db, *ds); err != nil {
		t.Fatal(err)
	}
	timeline := func() (staged, live string, running []string) {
		_ = u.pool.QueryRow(ctx, `select settings->'database'->>'timeline', live_settings->'database'->>'timeline' from services where id = $1`, u.db).Scan(&staged, &live)
		ds, _ := deploys.RunningOf(ctx, u.pool, u.d.Box, u.db)
		return staged, live, ds.Command
	}
	res := u.upgrade(t)
	if res.State != databases.RunPassed {
		t.Fatalf("result = %+v", res)
	}
	staged, live, running := timeline()
	if staged == "0a1" || staged != live || !slices.Equal(running, databases.ArchiveCommand(live)) {
		t.Fatalf("after the switch: %s %s %v", staged, live, running)
	}
	if err := u.d.GoBack(ctx, u.ws, u.db, res.Detail, u.users); err != nil {
		t.Fatal(err)
	}
	staged2, live2, running2 := timeline()
	if staged2 == staged || staged2 == "0a1" || staged2 != live2 || !slices.Equal(running2, databases.ArchiveCommand(live2)) {
		t.Fatalf("after Back: %s %s %v", staged2, live2, running2)
	}
	var version string
	_ = u.pool.QueryRow(ctx, `select live_settings->'database'->>'version' from services where id = $1`, u.db).Scan(&version)
	if version != "17" {
		t.Fatalf("version = %s", version)
	}
}

// #1290: an upgrade whose move made roles without a login says so in its
// result and Activity's words.
func TestUpgradeSaysRolesMadeWithoutALogin(t *testing.T) {
	u := newUpWorld(t)
	u.noLogin = []string{"reporter"}
	res := u.upgrade(t)
	if res.State != databases.RunPassed || !strings.Contains(res.Reason, "Made without a login") || !strings.Contains(res.Reason, "reporter") {
		t.Fatalf("result = %+v", res)
	}
	if s := databases.UpgradeSummary("notes-db", "17", "18", res); !strings.Contains(s, "Made without a login") {
		t.Fatalf("summary = %s", s)
	}
}
