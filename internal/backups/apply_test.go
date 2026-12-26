// Tests for applying a restore: an undo point first (nothing live changes
// if it fails), the copies stop before the live services switch volumes by
// a deploy, services sharing a volume are named and switched too, restored
// settings come back as changes waiting for review, the old volumes go after
// 7 days, and undo puts them back. Replacing directly needs the typed name.
package backups_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// applyWorld is a restore world whose services are live, with a fake deploy
// that records what each deploy saw.
type applyWorld struct {
	*restoreWorld
	dmu      sync.Mutex
	deployed [][]uuid.UUID
	seen     []string // the notes app's settings at each deploy
	order    []string // "push" and "deploy", in order
}

func newApplyWorld(t *testing.T) *applyWorld {
	t.Helper()
	r := newRestoreWorld(t)
	a := &applyWorld{restoreWorld: r}
	ctx := context.Background()
	if _, err := r.pool.Exec(ctx, `update services set settings = settings || '{"volumes":[{"name":"pgdata","path":"/var/lib/postgresql/data"}]}' where id = $1`, r.db); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where restore_of is null`); err != nil {
		t.Fatal(err)
	}
	push := r.d.Push
	r.d.Push = func(ctx context.Context, server uuid.UUID) error {
		a.dmu.Lock()
		a.order = append(a.order, "push")
		a.dmu.Unlock()
		return push(ctx, server)
	}
	r.d.Deploy = func(ctx context.Context, ws uuid.UUID, _ actions.Actor, ids []uuid.UUID) error {
		var st string
		_ = r.pool.QueryRow(ctx, `select settings::text from services where id = $1`, r.notes).Scan(&st)
		_, _ = r.pool.Exec(ctx, `update services set live_settings = settings where id = any($1)`, ids)
		a.dmu.Lock()
		defer a.dmu.Unlock()
		a.deployed = append(a.deployed, ids)
		a.seen = append(a.seen, st)
		a.order = append(a.order, "deploy")
		return nil
	}
	return a
}

func (a *applyWorld) settings(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := a.pool.QueryRow(context.Background(), `select settings::text from services where id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// ready starts a restore and returns its id.
func (a *applyWorld) ready(t *testing.T, parts []string) uuid.UUID {
	t.Helper()
	out := a.start(t, map[string]any{"parts": parts})
	id := out["id"].(uuid.UUID)
	if s := a.restore(t, id).State; s != "ready" {
		t.Fatalf("restore state = %s", s)
	}
	return id
}

func (a *applyWorld) apply(t *testing.T, id uuid.UUID) backups.Restore {
	t.Helper()
	if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	return a.restore(t, id)
}

func TestApplyTakesUndoFirst(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	before := a.settings(t, a.notes)
	answer := a.f.answer
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup {
			return proto.JobResult{ID: j.ID, Message: "Access Denied."}, true
		}
		return answer(s, j)
	}
	got := a.apply(t, id)
	if got.State != "ready" || !strings.Contains(got.Error, "undo point") {
		t.Fatalf("restore = %+v", got)
	}
	if a.settings(t, a.notes) != before || len(a.deployed) != 0 {
		t.Fatal("something live changed without an undo point")
	}
}

func TestApplySwitchesVolumesByDeploy(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	a.order = nil
	got := a.apply(t, id)
	if got.State != "applied" {
		t.Fatalf("restore = %+v", got)
	}
	suffix := strings.TrimPrefix(strings.Split(got.Address, ".")[0], "notes-restore-")
	if !strings.Contains(a.settings(t, a.notes), `"data-r`+suffix+`"`) || !strings.Contains(a.settings(t, a.db), `"pgdata-r`+suffix+`"`) {
		t.Fatalf("settings: notes %s, db %s", a.settings(t, a.notes), a.settings(t, a.db))
	}
	if len(a.deployed) != 1 || len(a.deployed[0]) != 2 {
		t.Fatalf("deploys = %v", a.deployed)
	}
	if len(a.order) < 2 || a.order[0] != "push" || a.order[len(a.order)-1] != "deploy" {
		t.Fatalf("order = %v (the copies must stop before the live services switch)", a.order)
	}
	var copies int
	_ = a.pool.QueryRow(context.Background(), `select count(*) from services where restore_of is not null`).Scan(&copies)
	var undo int
	_ = a.pool.QueryRow(context.Background(), `select count(*) from backup_runs where trigger = 'undo' and status = 'succeeded' and source_bytes = 1000`).Scan(&undo) // #1608: a move may read one as the last backup
	if copies != 0 || undo != 2 {
		t.Fatalf("copies %d, undo points %d", copies, undo)
	}
}

func TestApplySharedVolumeListsAllServices(t *testing.T) {
	a := newApplyWorld(t)
	s, err := a.exec(t, owner, "service.create", map[string]any{"environmentId": a.env, "kind": "app", "name": "worker",
		"image": "ghcr.io/org/worker", "tag": "v1", "settings": map[string]any{"volumes": []map[string]any{{"name": "data", "path": "/data"}}}})
	if err != nil {
		t.Fatal(err)
	}
	worker := s["id"].(uuid.UUID)
	_, _ = a.pool.Exec(context.Background(), `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, worker)
	id := a.ready(t, []string{"volumes"})
	if got := a.restore(t, id).AlsoAffected; len(got) != 1 || got[0] != "worker" {
		t.Fatalf("also affected = %v", got)
	}
	a.apply(t, id)
	if !strings.Contains(a.settings(t, worker), `"data-r`) {
		t.Fatalf("the worker still uses the old volume: %s", a.settings(t, worker))
	}
	if len(a.deployed) != 1 || len(a.deployed[0]) != 3 {
		t.Fatalf("deploys = %v", a.deployed)
	}
}

func TestSettingsComeBackStaged(t *testing.T) {
	a := newApplyWorld(t)
	answer := a.f.answer
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into == nil {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{
				Settings: []byte(`{"service":{"name":"notes"},"settings":{"port":4000,"volumes":[{"name":"data","path":"/data"}]},"running":null}`)}}, true
		}
		return answer(s, j)
	}
	id := a.ready(t, []string{"volumes", "settings"})
	// #1098: before Apply, the restore shows the backup's settings against
	// today's; the volume's name is the same in both, so only the port counts.
	if got := a.restore(t, id).Settings; len(got) != 1 || got[0].Target != "port" || got[0].After != "4000" {
		t.Fatalf("settings before apply = %+v, want port only", got)
	}
	a.apply(t, id)
	if len(a.seen) != 1 || strings.Contains(a.seen[0], "4000") {
		t.Fatalf("the restored settings went live with the deploy: %v", a.seen)
	}
	var st map[string]any
	_ = json.Unmarshal([]byte(a.settings(t, a.notes)), &st)
	vols := st["volumes"].([]any)
	if st["port"] != float64(4000) || !strings.HasPrefix(vols[0].(map[string]any)["name"].(string), "data-r") {
		t.Fatalf("settings after apply = %v", st)
	}
}

func TestApplyRefusedWithChangesWaiting(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	if _, err := a.pool.Exec(context.Background(), `update services set settings = settings || '{"port":5000}' where id = $1`, a.notes); err != nil {
		t.Fatal(err)
	}
	_, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id})
	if err == nil || !strings.Contains(err.Error(), "waiting to deploy") {
		t.Fatalf("apply = %v", err)
	}
	// #1099: the refusal names the changes, and the restore says which
	// parts Apply deploys, so its dialog can list them with Review and Discard.
	if !strings.Contains(err.Error(), "notes has 1 change waiting to deploy (port)") {
		t.Fatalf("the refusal does not name the change: %v", err)
	}
	x := a.restore(t, id)
	if x.EnvironmentID != a.env || !slices.Contains(x.Deploys, a.notes) {
		t.Fatalf("restore environment %s deploys %v, want %s with %s", x.EnvironmentID, x.Deploys, a.env, a.notes)
	}
}

func TestApplyNeedsAdmin(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	if _, err := a.exec(t, developer, "backup.restore.apply", map[string]any{"id": id}); err == nil {
		t.Fatal("a developer applied a restore")
	}
}

func TestReplacedVolumesRemovedAfter7Days(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	a.apply(t, id)
	count := func() int {
		n := 0
		for _, j := range a.f.sent {
			if j.Kind == proto.JobVolumeRemove {
				for _, v := range j.Backup.Volumes {
					if !strings.Contains(v, "-r") {
						n++
					}
				}
			}
		}
		return n
	}
	a.tick(t, a.now.Add(6*24*time.Hour))
	if n := count(); n != 0 {
		t.Fatalf("old volumes removed after 6 days: %d", n)
	}
	a.tick(t, a.now.Add(2*24*time.Hour))
	a.d.WaitRestores()
	if n := count(); n != 2 {
		t.Fatalf("old volumes removed after 8 days = %d, want 2", n)
	}
}

// #602: a replaced volume that a service's settings name again (put back
// by hand, the service stopped) is kept.
func TestReplacedVolumeStillNamedIsKept(t *testing.T) {
	a := newApplyWorld(t)
	var before string
	if err := a.pool.QueryRow(context.Background(), `select settings->'volumes'->0->>'name' from services where id = $1`, a.notes).Scan(&before); err != nil {
		t.Fatal(err)
	}
	full := deploys.VolumeName(a.env, before)
	id := a.ready(t, []string{"volumes"})
	a.apply(t, id)
	if _, err := a.pool.Exec(context.Background(), `update services set settings = jsonb_set(settings, '{volumes,0,name}', to_jsonb($2::text)) where id = $1`, a.notes, before); err != nil {
		t.Fatal(err)
	}
	a.tick(t, a.now.Add(8*24*time.Hour))
	a.d.WaitRestores()
	for _, j := range a.f.sent {
		if j.Kind == proto.JobVolumeRemove && slices.Contains(j.Backup.Volumes, full) {
			t.Fatalf("removed %s, which the settings name again", full)
		}
	}
}

func TestUndoPutsVolumesBack(t *testing.T) {
	a := newApplyWorld(t)
	before := a.settings(t, a.notes)
	id := a.ready(t, []string{"volumes"})
	a.apply(t, id)
	if _, err := a.exec(t, admin, "backup.undo", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	if got := a.settings(t, a.notes); got != before {
		t.Fatalf("after undo = %s, want %s", got, before)
	}
	if s := a.restore(t, id).State; s != "undone" {
		t.Fatalf("state = %s", s)
	}
}

// #1507 review: no restore into a database moving to a new version, or into
// a part that uses it: it would put the old settings back mid-move.
func TestNoRestoreDuringAnUpgrade(t *testing.T) {
	a := newApplyWorld(t)
	if _, err := a.pool.Exec(context.Background(), `insert into database_upgrade_runs (id, workspace_id, database_id, kind, from_version, to_version, state, detail)
		values ($1, $2, $3, 'upgrade', '17', '18', 'running', '{}')`, uuid.Must(uuid.NewV7()), a.ws, a.db); err != nil {
		t.Fatal(err)
	}
	in := map[string]any{"serviceId": a.db, "storageId": a.st, "at": a.now, "parts": []string{"volumes"}, "confirmName": "notes-db"}
	if _, err := a.exec(t, admin, "backup.restore.replace", in); err == nil || !strings.Contains(err.Error(), "is moving to a new version") {
		t.Fatalf("replace during an upgrade = %v", err)
	}
}

func TestReplaceNeedsTypedName(t *testing.T) {
	a := newApplyWorld(t)
	in := map[string]any{"serviceId": a.notes, "storageId": a.st, "at": a.now, "parts": []string{"volumes"}, "confirmName": "note"}
	if _, err := a.exec(t, admin, "backup.restore.replace", in); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("replace with the wrong name = %v", err)
	}
	in["confirmName"] = "notes"
	out, err := a.exec(t, admin, "backup.restore.replace", in)
	if err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	if s := a.restore(t, out["id"].(uuid.UUID)).State; s != "applied" {
		t.Fatalf("state = %s", s)
	}
}

// A restore whose apply failed after switching names the restored volumes in
// the live settings: discarding it would delete them, so only Undo is offered.
func TestDiscardRefusedOnceApplySwitched(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	a.d.Deploy = func(context.Context, uuid.UUID, actions.Actor, []uuid.UUID) error {
		return errors.New("the deploy failed: image pull")
	}
	got := a.apply(t, id)
	if got.State != "failed" {
		t.Fatalf("state = %s", got.State)
	}
	_, err := a.exec(t, developer, "backup.restore.discard", map[string]any{"id": id})
	if err == nil || !strings.Contains(err.Error(), "Undo") {
		t.Fatalf("discard after a switch = %v", err)
	}
	if _, err := a.exec(t, admin, "backup.undo", map[string]any{"id": id}); err != nil {
		t.Fatalf("undo after a failed switch = %v", err)
	}
}

// Two Apply clicks at once: one apply runs.
func TestApplyTwiceAtOnceRunsOnce(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id}); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	a.d.WaitRestores()
	if ok != 1 || len(a.deployed) != 1 {
		t.Fatalf("applies accepted = %d, deploys = %d", ok, len(a.deployed))
	}
	if got := a.restore(t, id); got.State != "applied" {
		t.Fatalf("state = %s", got.State)
	}
	if _, err := a.exec(t, admin, "backup.undo", map[string]any{"id": id}); err != nil {
		t.Fatalf("undo after a double click = %v (what came before was lost)", err)
	}
}

// A restore the control server was working on when it restarted is closed
// with a reason, keeping what Undo needs.
func TestRecoverClosesRestoresInProgress(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	if _, err := a.pool.Exec(context.Background(), `update restores set state = 'applying' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := a.s.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := a.restore(t, id)
	if got.State != "failed" || !strings.Contains(got.Error, "restarted") {
		t.Fatalf("restore after a restart = %+v", got)
	}
}

// Replacing directly has nobody to read the checks, so a failed check stops it.
func TestReplaceStopsOnFailedCheck(t *testing.T) {
	a := newApplyWorld(t)
	answer := a.f.answer
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			return proto.JobResult{ID: j.ID, Message: "The dump did not load: pg_restore: error"}, true
		}
		return answer(s, j)
	}
	out, err := a.exec(t, admin, "backup.restore.replace", map[string]any{"serviceId": a.notes, "storageId": a.st, "at": a.now,
		"parts": []string{"volumes"}, "confirmName": "notes"})
	if err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	got := a.restore(t, out["id"].(uuid.UUID))
	if got.State != "ready" || !strings.Contains(got.Error, "check") || len(a.deployed) != 0 {
		t.Fatalf("replace with a failed check = %+v, deploys %d", got, len(a.deployed))
	}
}

// A restore swapped in, and Undo after it, each give a database that keeps
// every change a new timeline (Phase 9 point-in-time, task 2).
func TestSwapAndUndoGiveANewTimeline(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	cmd, _ := json.Marshal(databases.ArchiveCommand("0a1"))
	if _, err := a.pool.Exec(ctx, `update services set
		settings = jsonb_set(settings, '{command}', $2::jsonb) || jsonb_build_object('database', settings->'database' || '{"archive":true,"statements":true,"timeline":"0a1"}')
		where id = $1`, a.db, cmd); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(ctx, `update services set live_settings = settings where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	notes := a.settings(t, a.notes)
	timeline := func() (string, []string) {
		var tl string
		var raw []byte
		_ = a.pool.QueryRow(ctx, `select live_settings->'database'->>'timeline', live_settings->'command' from services where id = $1`, a.db).Scan(&tl, &raw)
		var c []string
		_ = json.Unmarshal(raw, &c)
		return tl, c
	}
	id := a.ready(t, []string{"volumes"})
	if got := a.apply(t, id); got.State != "applied" {
		t.Fatalf("restore = %+v", got)
	}
	swapped, c := timeline()
	if swapped == "0a1" || !slices.Equal(c, databases.ArchiveCommand(swapped)) {
		t.Fatalf("after the swap: %s %v", swapped, c)
	}
	if !strings.Contains(a.settings(t, a.notes), "data-r") || strings.Contains(a.settings(t, a.notes), "timeline") {
		t.Fatalf("an app's settings got a timeline: %s (was %s)", a.settings(t, a.notes), notes)
	}
	if _, err := a.exec(t, admin, "backup.undo", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	undone, c := timeline()
	if undone == "0a1" || undone == swapped || !slices.Equal(c, databases.ArchiveCommand(undone)) {
		t.Fatalf("after Undo: %s %v", undone, c)
	}
}

// #866: a part left unticked at Apply keeps its live data, settings and no
// undo point is taken for it; only the ticked part switches, its undo puts
// back only it, and the unticked part's restored volumes are removed.
func TestApplyPutsBackOnlyTheTickedParts(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	notesBefore := a.settings(t, a.notes)
	if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id, "parts": []uuid.UUID{a.db}}); err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	got := a.restore(t, id)
	if got.State != "applied" {
		t.Fatalf("restore = %+v", got)
	}
	suffix := strings.TrimPrefix(strings.Split(got.Address, ".")[0], "notes-restore-")
	if !strings.Contains(a.settings(t, a.db), `"pgdata-r`+suffix+`"`) {
		t.Fatalf("the ticked database did not switch: %s", a.settings(t, a.db))
	}
	if a.settings(t, a.notes) != notesBefore {
		t.Fatalf("the unticked app changed: %s, was %s", a.settings(t, a.notes), notesBefore)
	}
	if len(a.deployed) != 1 || len(a.deployed[0]) != 1 || a.deployed[0][0] != a.db {
		t.Fatalf("deploys = %v; want only the database", a.deployed)
	}
	var undo int
	_ = a.pool.QueryRow(context.Background(), `select count(*) from backup_runs where trigger = 'undo' and service_id = $1`, a.notes).Scan(&undo)
	if undo != 0 {
		t.Fatalf("%d undo points for the unticked app; want none", undo)
	}
	removed := false
	// Docker names carry a prefix (ss-vol-<env>-data-r<suffix>).
	for _, j := range a.f.sent {
		if j.Kind != proto.JobVolumeRemove {
			continue
		}
		for _, v := range j.Backup.Volumes {
			if strings.HasSuffix(v, "-pgdata-r"+suffix) {
				t.Fatal("removed the restored volume the database now uses")
			}
			if strings.HasSuffix(v, "-data-r"+suffix) {
				removed = true
			}
		}
	}
	if !removed {
		t.Fatal("the unticked app's restored volume was left on the server")
	}
	// Undo puts back only the database.
	if _, err := a.exec(t, admin, "backup.undo", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	if strings.Contains(a.settings(t, a.db), `"pgdata-r`) || a.settings(t, a.notes) != notesBefore {
		t.Fatalf("after undo: db %s, notes %s", a.settings(t, a.db), a.settings(t, a.notes))
	}
}

// #866: Apply refuses a part that is not in the restore.
func TestApplyRefusesAPartNotInTheRestore(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id, "parts": []uuid.UUID{uuid.New()}}); err == nil || !strings.Contains(err.Error(), "not part of this restore") {
		t.Fatalf("apply with a stranger part = %v", err)
	}
	if s := a.restore(t, id).State; s != "ready" {
		t.Fatalf("state = %s, want still ready", s)
	}
}

// #866: an empty list of parts is refused, never read as "put back all".
func TestApplyRefusesNoPartsTicked(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	before := a.settings(t, a.notes)
	if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id, "parts": []uuid.UUID{}}); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("apply with nothing ticked = %v", err)
	}
	if a.settings(t, a.notes) != before || len(a.deployed) != 0 {
		t.Fatal("something changed with nothing ticked")
	}
}

// #866: a part that shares a volume with one ticked can't be left unticked:
// the shared data moves together, so Apply says so and changes nothing.
func TestApplyRefusesSplittingASharedVolume(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{volumes}', settings->'volumes' || '[{"name":"data","path":"/shared"}]'::jsonb) where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(ctx, `update services set live_settings = settings where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	id := a.ready(t, []string{"volumes"})
	before := a.settings(t, a.db)
	_, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id, "parts": []uuid.UUID{a.notes}})
	if err == nil || !strings.Contains(err.Error(), "shares its data") {
		t.Fatalf("apply leaving out a part that shares a volume = %v", err)
	}
	if a.settings(t, a.db) != before || len(a.deployed) != 0 {
		t.Fatal("something changed though the apply was refused")
	}
}

// #1141: a waiting change to a shared variable goes live with any deploy in
// its environment, a restore's included, so Apply waits for it too, and says
// which.
func TestApplyRefusedWithASharedVariableWaiting(t *testing.T) {
	a := newApplyWorld(t)
	variables.RegisterActions(a.reg, a.d.Box)
	id := a.ready(t, []string{"volumes"})
	if _, err := a.exec(t, admin, "variable.set", map[string]any{"environmentId": a.env, "name": "API_KEY", "value": "new-key"}); err != nil {
		t.Fatal(err)
	}
	_, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id})
	if err == nil || !strings.Contains(err.Error(), "shared variable") || !strings.Contains(err.Error(), "API_KEY") {
		t.Fatalf("apply with a shared variable waiting = %v", err)
	}
}

// #1149 review: a change made while Apply makes its undo points (minutes,
// sometimes) would go live with the restore: Apply looks again before it
// stops anything, and goes back to ready with nothing live changed.
func TestApplyLooksAgainBeforeItChangesAnything(t *testing.T) {
	a := newApplyWorld(t)
	variables.RegisterActions(a.reg, a.d.Box)
	id := a.ready(t, []string{"volumes"})
	answer := a.f.answer
	staged := false
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && !staged { // the undo point: a teammate edits meanwhile
			staged = true
			if _, err := a.exec(t, admin, "variable.set", map[string]any{"environmentId": a.env, "name": "API_KEY", "value": "new"}); err != nil {
				t.Error(err)
			}
		}
		return answer(s, j)
	}
	x := a.apply(t, id)
	if len(a.deployed) != 0 {
		t.Fatalf("the restore deployed with a change made during Apply: %v", a.deployed)
	}
	if x.State != backups.RestoreReady || !strings.Contains(x.Error, "API_KEY") {
		t.Fatalf("restore %s %q, want ready, naming the change", x.State, x.Error)
	}
}

// #733 review: a restore point from before a database was added keeps that
// database's live data: the check says so, and Apply brings its newest
// live data into the copy just before the switch.
func TestApplyKeepsDatabasesThePointLacks(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,databases}', '["shop"]'),
		live_settings = jsonb_set(live_settings, '{database,databases}', '["shop"]') where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	answer := a.f.answer
	var carried, reopened []string
	frozen := false
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && len(j.Backup.Reopen) > 0 {
			reopened = append(reopened, j.Backup.Reopen...)
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			if len(j.Backup.Carry) > 0 {
				carried = append(carried, j.Backup.Carry...)
				frozen = frozen || j.Backup.Freeze
				// A restart from here on must still open shop: marked first.
				var closed bool
				if err := a.pool.QueryRow(ctx, `select coalesce((detail->>'closed')::boolean, false) from restores where state = 'applying'`).Scan(&closed); err != nil || !closed {
					t.Errorf("closing shop before it is marked closed (%v)", err)
				}
			}
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Tables: []proto.Count{{Name: "notes", N: 3}}, Kept: []string{"shop"}}}, true
		}
		return answer(s, j)
	}
	id := a.ready(t, []string{"volumes"})
	var checks string
	if err := a.pool.QueryRow(ctx, `select checks::text from restores where id = $1`, id).Scan(&checks); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(checks, "shop is not in this backup; it keeps its data.") {
		t.Fatalf("checks = %s", checks)
	}
	if got := a.apply(t, id); got.State != "applied" {
		t.Fatalf("apply = %+v", got)
	}
	if len(carried) != 1 || carried[0] != "shop" || !frozen {
		t.Fatalf("carried before the switch = %v (closed first: %v), want shop, closed", carried, frozen)
	}
	if len(reopened) != 0 {
		t.Fatalf("opened again after a good switch: %v", reopened)
	}
	// Undo puts the old data back, whose shop the last copy closed: open again.
	if _, err := a.exec(t, admin, "backup.undo", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	if len(reopened) != 1 || reopened[0] != "shop" {
		t.Fatalf("opened again after Undo = %v, want shop", reopened)
	}

	// An Apply that fails after the last copy leaves shop open again.
	reopened, carried = nil, nil
	id = a.ready(t, []string{"volumes"})
	a.d.Push = func(context.Context, uuid.UUID) error { return errors.New("the server went away") }
	if got := a.apply(t, id); got.State != "failed" {
		t.Fatalf("apply with the server gone = %+v", got)
	}
	if len(carried) != 1 || len(reopened) != 1 || reopened[0] != "shop" {
		t.Fatalf("after a failed Apply: carried %v, opened again %v; want shop open again", carried, reopened)
	}
}

// #733 review 4: a control server that restarts between Apply's last copy
// (which closed shop) and the switch opens shop again once the server
// answers; so does Discard of a restore left closed.
func TestRestartMidApplyOpensTheKeptDatabases(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,databases}', '["shop"]'),
		live_settings = jsonb_set(live_settings, '{database,databases}', '["shop"]') where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	answer := a.f.answer
	var reopened []string
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && len(j.Backup.Reopen) > 0 {
			reopened = append(reopened, j.Backup.Reopen...)
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Tables: []proto.Count{{Name: "notes", N: 3}}, Kept: []string{"shop"}}}, true
		}
		return answer(s, j)
	}
	online := func(on bool) {
		a.f.mu.Lock()
		a.f.online[a.server] = on
		a.f.mu.Unlock()
	}
	closed := func(id uuid.UUID) bool {
		var c bool
		if err := a.pool.QueryRow(ctx, `select coalesce((detail->>'closed')::boolean, false) from restores where id = $1`, id).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	// The state a restart leaves: applying, shop marked closed, then the
	// control server starts again before its helper is back.
	id := a.ready(t, []string{"volumes"})
	if _, err := a.pool.Exec(ctx, `update restores set state = 'applying', detail = jsonb_set(detail, '{closed}', 'true') where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	online(false)
	if err := a.s.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	got := a.restore(t, id)
	if got.State != "failed" || !strings.Contains(got.Error, "open again as soon as the server answers") {
		t.Fatalf("restore after a restart = %+v", got)
	}
	_ = a.s.Tick(ctx)
	a.d.WaitRestores()
	if len(reopened) != 0 || !closed(id) {
		t.Fatalf("with the helper away: opened %v, still marked closed %v", reopened, closed(id))
	}
	online(true)
	_ = a.s.Tick(ctx)
	a.d.WaitRestores()
	if len(reopened) != 1 || reopened[0] != "shop" || closed(id) {
		t.Fatalf("with the helper back: opened %v, still marked closed %v; want shop open", reopened, closed(id))
	}
	_ = a.s.Tick(ctx)
	a.d.WaitRestores()
	if len(reopened) != 1 {
		t.Fatalf("opened again once open: %v", reopened)
	}

	// Discard of a failed restore still marked closed opens shop too.
	reopened = nil
	if _, err := a.pool.Exec(ctx, `update restores set detail = jsonb_set(detail, '{closed}', 'true') where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(t, admin, "backup.restore.discard", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	a.d.WaitRestores()
	if len(reopened) != 1 || reopened[0] != "shop" || closed(id) {
		t.Fatalf("after Discard: opened %v, still marked closed %v", reopened, closed(id))
	}
}

// #733 review 5: the last copy closes shop on the helper but its answer is
// lost, and the helper is away: shop cannot be opened now. The restore
// fails (not back to ready, which the scheduler leaves alone), and shop is
// opened once the helper answers. A restore whose live part was deleted
// since stops trying, with one Activity line.
func TestLostFreezeAnswerStillOpensTheKeptDatabases(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,databases}', '["shop"]'),
		live_settings = jsonb_set(live_settings, '{database,databases}', '["shop"]') where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	answer := a.f.answer
	var reopened []string
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && len(j.Backup.Reopen) > 0 {
			reopened = append(reopened, j.Backup.Reopen...)
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		if j.Kind == proto.JobBackupRestore && j.Backup.Freeze {
			// Closed on the helper; the answer never comes, and the helper
			// goes away (RunJob holds the fleet's lock here).
			a.f.online[s] = false
			return proto.JobResult{ID: j.ID, Message: "the connection to the server was lost"}, true
		}
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Tables: []proto.Count{{Name: "notes", N: 3}}, Kept: []string{"shop"}}}, true
		}
		return answer(s, j)
	}
	online := func(on bool) {
		a.f.mu.Lock()
		a.f.online[a.server] = on
		a.f.mu.Unlock()
	}
	closed := func(id uuid.UUID) bool {
		var c bool
		if err := a.pool.QueryRow(ctx, `select coalesce((detail->>'closed')::boolean, false) from restores where id = $1`, id).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	id := a.ready(t, []string{"volumes"})
	got := a.apply(t, id)
	if got.State != "failed" || !strings.Contains(got.Error, "opens them as soon as the server answers") || !closed(id) {
		t.Fatalf("apply with the freeze answer lost and the helper away = %+v (closed %v), want failed, still closed", got, closed(id))
	}
	if len(reopened) != 0 {
		t.Fatalf("opened with the helper away: %v", reopened)
	}
	_ = a.s.Tick(ctx)
	a.d.WaitRestores()
	if len(reopened) != 0 || !closed(id) {
		t.Fatalf("a round with the helper away: opened %v, closed %v", reopened, closed(id))
	}
	online(true)
	_ = a.s.Tick(ctx)
	a.d.WaitRestores()
	if len(reopened) != 1 || reopened[0] != "shop" || closed(id) {
		t.Fatalf("with the helper back: opened %v, still closed %v; want shop open", reopened, closed(id))
	}

	// Closed again, then the live part is deleted (the helper away): the
	// next round stops trying and says so once.
	reopened = nil
	if _, err := a.pool.Exec(ctx, `update restores set detail = jsonb_set(detail, '{closed}', 'true') where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	online(false)
	if _, err := a.pool.Exec(ctx, `delete from services where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := a.pool.QueryRow(ctx, `select count(*) from restores where id = $1`, id).Scan(&left); err != nil || left == 0 {
		t.Skipf("the restore went with its part (%v): nothing to retry", err)
	}
	for range 2 {
		_ = a.s.Tick(ctx)
		a.d.WaitRestores()
	}
	var said int
	_ = a.pool.QueryRow(ctx, `select count(*) from activity where summary like '%was deleted, so shop no longer needs opening again%'`).Scan(&said)
	if len(reopened) != 0 || closed(id) || said != 1 {
		t.Fatalf("with the live part deleted: opened %v, still closed %v, said %d times; want done, said once", reopened, closed(id), said)
	}
}

// #733 review 6: once the settings have switched, nothing opens the closed
// databases by itself; a deploy that failed, or a restart during it, says
// how they open again.
func TestClosedDatabasesAfterTheSwitchSayHowTheyOpen(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,databases}', '["shop"]'),
		live_settings = jsonb_set(live_settings, '{database,databases}', '["shop"]') where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	answer := a.f.answer
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && len(j.Backup.Reopen) > 0 {
			t.Errorf("opened after the switch: %v", j.Backup.Reopen)
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Tables: []proto.Count{{Name: "notes", N: 3}}, Kept: []string{"shop"}}}, true
		}
		return answer(s, j)
	}
	const words = "shop in notes-db stays closed until you Undo or deploy again."
	// The deploy that switches fails.
	id := a.ready(t, []string{"volumes"})
	deploy := a.d.Deploy
	a.d.Deploy = func(context.Context, uuid.UUID, actions.Actor, []uuid.UUID) error {
		return errors.New("the server went away")
	}
	got := a.apply(t, id)
	if got.State != "failed" || !strings.Contains(got.Error, "Undo puts the services back. "+words) {
		t.Fatalf("a failed deploy after the switch = %+v", got)
	}
	a.d.Deploy = deploy
	// A restart during that deploy: settings switched, shop closed.
	id2 := a.ready(t, []string{"volumes"})
	if _, err := a.pool.Exec(ctx, `update restores set state = 'applying',
		detail = jsonb_set(jsonb_set(detail, '{closed}', 'true'), '{previous}', '{"x":"e30="}') where id = $1`, id2); err != nil {
		t.Fatal(err)
	}
	if err := a.s.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	got = a.restore(t, id2)
	if got.State != "failed" || !strings.Contains(got.Error, "use Undo if it had started switching. "+words) || strings.Contains(got.Error, "as soon as the server answers") {
		t.Fatalf("a restart after the switch = %+v", got)
	}
}

// #733 review: a restore of a stopped part whose point lacks a database
// says to start the part first, by its name.
func TestRestoreOfAStoppedPartSaysStartItFirst(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,databases}', '["shop"]') where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	answer := a.f.answer
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			return proto.JobResult{ID: j.ID, Message: "shop is not in this backup, and its live data could not be kept, so nothing was restored: the live database is not running",
				Backup: &proto.BackupResult{Stopped: []string{"shop"}}}, true
		}
		return answer(s, j)
	}
	out := a.start(t, map[string]any{"parts": []string{"volumes"}})
	var checks string
	if err := a.pool.QueryRow(ctx, `select checks::text from restores where id = $1`, out["id"]).Scan(&checks); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(checks, "notes-db is stopped, so shop cannot keep its live data. Start notes-db first, then restore again.") {
		t.Fatalf("checks = %s", checks)
	}
}

// #1448: an apply or an undo whose deploy would be refused out of hand is
// refused before anything live is closed or replaced.
func TestApplyAndUndoRefusedBeforeAnythingChangesWhenTheDeployWouldBe(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	why := actions.Invalid("main-01 is the machine the control server itself runs on.")
	// Making the test copy pushed already: only what comes after counts.
	a.dmu.Lock()
	before := len(a.order)
	a.dmu.Unlock()
	refuse := true
	var asked []uuid.UUID
	a.d.MayDeploy = func(_ context.Context, _ db.Querier, env uuid.UUID) error {
		asked = append(asked, env)
		if refuse {
			return why
		}
		return nil
	}
	if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id}); !errors.Is(err, why) {
		t.Fatalf("apply = %v", err)
	}
	if x := a.restore(t, id); x.State != backups.RestoreReady || len(a.deployed) != 0 || len(a.order) != before {
		t.Fatalf("a refused apply changed something: state %s, deployed %v, order %v", x.State, a.deployed, a.order)
	}
	if len(asked) != 1 || asked[0] == uuid.Nil {
		t.Fatalf("asked about %v", asked)
	}
	if _, err := a.exec(t, admin, "backup.undo", map[string]any{"id": id}); !errors.Is(err, why) {
		t.Fatalf("undo = %v", err)
	}
	// Allowed, it applies as before.
	refuse = false
	if _, err := a.exec(t, admin, "backup.restore.apply", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
}

// removedVolumes are the volumes servers were asked to remove.
func (a *applyWorld) removedVolumes() []string {
	a.f.mu.Lock()
	defer a.f.mu.Unlock()
	var out []string
	for _, j := range a.f.sent {
		if j.Kind == proto.JobVolumeRemove {
			out = append(out, j.Backup.Volumes...)
		}
	}
	return out
}

// #2270: a restore of only a database's settings leaves its data alone: the
// live database keeps its volume, and what the settings from then say of the
// data (an older volume's name, an older version) is not put back.
func TestSettingsOnlyRestoreKeepsTheDatabasesData(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,timeline}', '"now"'),
		live_settings = jsonb_set(live_settings, '{database,timeline}', '"now"') where id = $1`, a.db); err != nil {
		t.Fatal(err)
	}
	answer := a.f.answer
	a.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into == nil {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{
				Settings: []byte(`{"settings":{"memoryBytes":1073741824,"volumes":[{"name":"pgdata-old","path":"/var/lib/postgresql/data"}],
					"database":{"engine":"postgres","version":"16","user":"notes","dbName":"notes","timeline":"then"}}}`)}}, true
		}
		return answer(s, j)
	}
	id := a.start(t, map[string]any{"serviceId": a.db, "parts": []string{"settings"}})["id"].(uuid.UUID)
	got := a.restore(t, id)
	if len(got.Deploys) != 0 {
		t.Fatalf("it would deploy %v", got.Deploys)
	}
	for _, c := range got.Settings {
		if c.Target != "memoryBytes" && !strings.Contains(strings.ToLower(c.Target), "memory") {
			t.Errorf("before Apply it shows %+v, which it does not put back", c)
		}
	}
	if got = a.apply(t, id); got.State != "applied" {
		t.Fatalf("restore = %+v", got)
	}
	if len(a.deployed) != 0 {
		t.Fatalf("the live database was deployed: %v", a.deployed)
	}
	var st struct {
		MemoryBytes int64 `json:"memoryBytes"`
		Volumes     []struct{ Name string }
		Database    databases.Settings
	}
	if err := json.Unmarshal([]byte(a.settings(t, a.db)), &st); err != nil {
		t.Fatal(err)
	}
	if st.MemoryBytes != 1<<30 {
		t.Fatalf("the restored setting is missing: %+v", st)
	}
	if len(st.Volumes) != 1 || st.Volumes[0].Name != "pgdata" || st.Database.Version != "18" || st.Database.Timeline != "now" {
		t.Fatalf("the settings from then moved the database off its data: %+v", st)
	}
	a.d.WaitRestores()
	gone := a.removedVolumes()
	if slices.Contains(gone, deploys.VolumeName(a.env, "pgdata")) {
		t.Fatalf("the live volume was removed: %v", gone)
	}
	if !slices.ContainsFunc(gone, func(v string) bool { return strings.HasPrefix(v, deploys.VolumeName(a.env, "pgdata-r")) }) {
		t.Fatalf("the test copy's empty volume was left on the server: %v", gone)
	}
}

// #2269: the deploy that switches to the restored data failed and nobody
// pressed Undo. While the app still runs on its old data, both stay and Undo
// works; once it runs on the restored data, that data is never cleaned up.
func TestRestoredDataTheSettingsNameIsNeverRemoved(t *testing.T) {
	a := newApplyWorld(t)
	ctx := context.Background()
	id := a.ready(t, []string{"volumes"})
	a.d.Deploy = func(context.Context, uuid.UUID, actions.Actor, []uuid.UUID) error {
		return errors.New("the deploy failed: image pull")
	}
	if got := a.apply(t, id); got.State != "failed" {
		t.Fatalf("state = %s", got.State)
	}
	rounds := func(days int) {
		for range 3 {
			a.tick(t, a.now.Add(time.Duration(days)*24*time.Hour))
			a.d.WaitRestores()
		}
	}
	rounds(8)
	if gone := a.removedVolumes(); len(gone) != 0 {
		t.Fatalf("removed %v while the app runs on the old data and its settings name the restored", gone)
	}
	if s := a.restore(t, id).State; s != "failed" {
		t.Fatalf("state = %s, want failed: Undo is still possible", s)
	}
	// It is deployed by hand: the restored data is live.
	if _, err := a.pool.Exec(ctx, `update services set live_settings = settings where restore_of is null`); err != nil {
		t.Fatal(err)
	}
	rounds(8)
	gone := a.removedVolumes()
	for _, v := range gone {
		if strings.Contains(v, "-r") {
			t.Fatalf("removed the live restored volume %s", v)
		}
	}
	if !slices.Contains(gone, deploys.VolumeName(a.env, "data")) || !slices.Contains(gone, deploys.VolumeName(a.env, "pgdata")) {
		t.Fatalf("the replaced volumes were not removed: %v", gone)
	}
	if s := a.restore(t, id).State; s != "failed" {
		t.Fatalf("state = %s: a test copy was said to be removed", s)
	}
	if _, err := a.exec(t, developer, "backup.restore.discard", map[string]any{"id": id}); err == nil {
		t.Fatal("the live data could be discarded")
	}
}
