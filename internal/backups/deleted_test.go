// Tests for a deleted app's backups (#1031): deleting an app keeps its
// restore points restorable for 30 days by default, "Restore into a new app"
// builds a new app from them within that time, after 30 days the scheduler
// removes them and only them, "Delete its backups now" removes them at
// once, and the bucket map names the deleted app until they are gone.
package backups_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// deletedWorld is a restore world (the app Shop: notes with a volume, its
// PostgreSQL notes-db, and shop-web, all backed up) beside a second app,
// Blog, whose backups must never be touched by Shop's.
type deletedWorld struct {
	*restoreWorld
	project  uuid.UUID // Shop
	blog     uuid.UUID // Blog's one part
	blogEnv  uuid.UUID
	points   map[string]string // "<part name>/<part>" -> snapshot, Shop's newest
	all      []string          // every snapshot of Shop's
	tags     []string          // the service tags of Shop's parts
	dmu      sync.Mutex
	deployed [][]uuid.UUID
}

func newDeletedWorld(t *testing.T) *deletedWorld {
	t.Helper()
	r := newRestoreWorld(t)
	x := &deletedWorld{restoreWorld: r, points: map[string]string{}}
	ctx := context.Background()
	if err := r.pool.QueryRow(ctx, `select project_id from environments where id = $1`, r.env).Scan(&x.project); err != nil {
		t.Fatal(err)
	}
	// A plain variable and a secret on notes: the secret's value never
	// outlives the app, its name does.
	if err := variables.Insert(ctx, r.pool, r.d.Box, r.ws, r.env, &r.notes, "MODE", "busy", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	// #1225: one filled in at deploy, one the app's own (Add an app's mark).
	if err := variables.Insert(ctx, r.pool, r.d.Box, r.ws, r.env, &r.notes, "MODE_URL", "${MODE}/x", variables.Meta{Version: 1, Expand: true}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, r.pool, r.d.Box, r.ws, r.env, nil, "APP_NAME", "shop", variables.Meta{Version: 1, ForApp: true, LimitedTo: []uuid.UUID{r.notes}}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, r.pool, r.d.Box, r.ws, r.env, &r.notes, "LINKED_URL", "${MODE}", variables.Meta{Version: 1, Secret: true, Expand: true}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, r.pool, r.d.Box, r.ws, r.env, &r.notes, "API_TOKEN", "tok-secret-value", variables.Meta{Secret: true, Version: 1}); err != nil {
		t.Fatal(err)
	}
	p, err := r.exec(t, owner, "project.create", map[string]any{"name": "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := r.exec(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": r.server})
	if err != nil {
		t.Fatal(err)
	}
	x.blogEnv = e["id"].(uuid.UUID)
	s, err := r.exec(t, owner, "service.create", map[string]any{"environmentId": x.blogEnv, "kind": "app", "name": "blog-web",
		"image": "ghcr.io/org/blog", "tag": "v1", "settings": map[string]any{"port": 3000}})
	if err != nil {
		t.Fatal(err)
	}
	x.blog = s["id"].(uuid.UUID)
	for i := 8; i < 12; i++ {
		r.tick(t, at(2, i))
	}
	if len(r.runs(t, x.blog)) == 0 {
		t.Fatal("Blog has no backup")
	}
	rows, err := r.pool.Query(ctx, `select s.name, b.part, b.snapshot_id from backup_runs b join services s on s.id = b.service_id
		join environments e on e.id = s.environment_id
		where e.project_id = $1 and b.status = 'succeeded' and b.snapshot_id <> '' order by b.finished_at`, x.project)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name, part, snap string
		if err := rows.Scan(&name, &part, &snap); err != nil {
			t.Fatal(err)
		}
		x.points[name+"/"+part] = snap
		x.all = append(x.all, snap)
	}
	rows.Close()
	trows, err := r.pool.Query(ctx, `select 'service:' || s.id from services s join environments e on e.id = s.environment_id where e.project_id = $1`, x.project)
	if err != nil {
		t.Fatal(err)
	}
	for trows.Next() {
		var tag string
		_ = trows.Scan(&tag)
		x.tags = append(x.tags, tag)
	}
	trows.Close()
	for _, want := range []string{"notes/volumes", "notes-db/database"} {
		if x.points[want] == "" {
			t.Fatalf("Shop has no %s point: %v", want, x.points)
		}
	}
	r.d.Deploy = func(_ context.Context, _ uuid.UUID, _ actions.Actor, ids []uuid.UUID) error {
		x.dmu.Lock()
		defer x.dmu.Unlock()
		x.deployed = append(x.deployed, slices.Clone(ids))
		return nil
	}
	return x
}

// deleteShop deletes the app Shop with its parts, keeping or deleting its
// backups.
func (x *deletedWorld) deleteShop(t *testing.T, deleteBackups bool) map[string]any {
	t.Helper()
	out, err := x.exec(t, owner, "project.delete", map[string]any{"projectId": x.project, "withParts": true, "deleteBackups": deleteBackups})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// deleted is Shop as Backups lists it, or nil once it is no longer listed.
func (x *deletedWorld) deleted(t *testing.T) *backups.DeletedApp {
	t.Helper()
	list, err := backups.DeletedApps(context.Background(), x.pool, x.ws, owner)
	if err != nil {
		t.Fatal(err)
	}
	for i := range list {
		if list[i].Name == "Shop" {
			return &list[i]
		}
	}
	return nil
}

// forgotten are what every removal forget named: the part tags of a forget
// with nothing to keep, then snapshots by name.
func (x *deletedWorld) forgotten() (tags, names []string) {
	x.f.mu.Lock()
	defer x.f.mu.Unlock()
	for _, j := range x.f.sent {
		if j.Kind != proto.JobBackupForget || j.Backup == nil {
			continue
		}
		names = append(names, j.Backup.ForgetIDs...)
		if k := j.Backup.Keep; k != nil && *k == (proto.Retention{}) {
			if len(j.Backup.Tags) == 0 {
				panic("a forget with nothing to keep and no tag removes everything")
			}
			tags = append(tags, j.Backup.Tags...)
		}
	}
	return tags, names
}

// shopTags are the service tags of Shop's parts.
func (x *deletedWorld) shopTags(*testing.T) []string { return x.tags }

func (x *deletedWorld) activity(t *testing.T, action string) []activity.Row {
	t.Helper()
	rows, err := activity.List(context.Background(), x.pool, x.ws, activity.Filter{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	var out []activity.Row
	for _, r := range rows {
		if r.Action == action {
			out = append(out, r)
		}
	}
	return out
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}

func TestDeleteKeepsBackupsFor30Days(t *testing.T) {
	x := newDeletedWorld(t)
	out := x.deleteShop(t, false)
	want := x.now.Add(30 * 24 * time.Hour)
	if got, _ := out["backupsKeptUntil"].(time.Time); !got.Equal(want) {
		t.Fatalf("kept until %v, want %v (output %v)", out["backupsKeptUntil"], want, out)
	}
	d := x.deleted(t)
	if d == nil || !d.KeepUntil.Equal(want) || d.State != "kept" || d.Points != len(x.all) {
		t.Fatalf("deleted app = %+v, want kept until %v with %d points", d, want, len(x.all))
	}
	names := []string{}
	for _, p := range d.Parts {
		names = append(names, p.Name)
	}
	if !sameSet(names, []string{"notes", "notes-db", "shop-web"}) {
		t.Fatalf("parts = %v", names)
	}
	if a := x.activity(t, "project.delete"); len(a) != 1 || !strings.Contains(a[0].Summary, "kept until") {
		t.Fatalf("activity = %+v", a)
	}
	// Nothing goes before its 30 days.
	x.tick(t, want.Add(-time.Minute))
	if tags, names := x.forgotten(); len(tags)+len(names) != 0 {
		t.Fatalf("forgotten before 30 days: %v %v", tags, names)
	}
	if d := x.deleted(t); d == nil || d.State != "kept" {
		t.Fatalf("deleted app after 29 days = %+v", d)
	}
}

func TestRestoreDeletedAppIntoNewApp(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	// A newer undo point (the data before a restore was applied) is never
	// what comes back.
	if _, err := x.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, snapshot_id, trigger, queued_at, finished_at)
		values ($1, $2, $3, $4, 'database', 'succeeded', 'abcabcabcabc', 'undo', $5, $5)`, uuid.New(), x.ws, x.db, x.st, x.now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	x.deleteShop(t, false)
	d := x.deleted(t)
	x.setNow(x.now.Add(10 * 24 * time.Hour))
	x.f.mu.Lock()
	x.f.sent = nil
	x.f.mu.Unlock()
	out, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": d.ID, "name": "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	x.d.WaitRestores()
	project := out["projectId"].(uuid.UUID)
	if project == x.project {
		t.Fatal("the restore reused the deleted app's id")
	}
	var env uuid.UUID
	var name string
	if err := x.pool.QueryRow(ctx, `select e.id, p.name from environments e join projects p on p.id = e.project_id
		where p.workspace_id = $1 and p.id = $2 and e.name = 'production'`, x.ws, project).Scan(&env, &name); err != nil {
		t.Fatal(err)
	}
	if name != "Shop" {
		t.Fatalf("new app = %q", name)
	}
	ids := map[string]uuid.UUID{}
	rows, _ := x.pool.Query(ctx, `select name, id from services where environment_id = $1`, env)
	for rows.Next() {
		var n string
		var id uuid.UUID
		_ = rows.Scan(&n, &id)
		ids[n] = id
	}
	rows.Close()
	if len(ids) != 3 || ids["notes"] == uuid.Nil || ids["notes-db"] == uuid.Nil || ids["shop-web"] == uuid.Nil {
		t.Fatalf("new parts = %v", ids)
	}
	var linked bool
	_ = x.pool.QueryRow(ctx, `select exists (select 1 from database_links where database_id = $1 and service_id = $2)`, ids["notes-db"], ids["notes"]).Scan(&linked)
	if !linked {
		t.Fatal("notes is not linked to its database again")
	}
	// The plain variable comes back with its value; the secret by name only,
	// as a variable the first deploy asks for.
	if v, _ := variables.ValueOf(ctx, x.pool, x.d.Box, x.ws, ids["notes"], "MODE"); v != "busy" {
		t.Fatalf("MODE = %q", v)
	}
	// #1225: a value filled in at deploy still is; the app's mark stays.
	r, err := variables.Resolve(ctx, x.pool, x.d.Box, x.ws, ids["notes"], nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if r.Env["MODE_URL"] != "busy/x" {
		t.Fatalf("MODE_URL = %q, want it filled in (busy/x)", r.Env["MODE_URL"])
	}
	if r.Env["LINKED_URL"] != "busy" {
		t.Fatalf("LINKED_URL = %q, want the link kept (busy)", r.Env["LINKED_URL"])
	}
	var forApp bool
	if err := x.pool.QueryRow(ctx, `select coalesce((next->>'forApp')::boolean, false) from variables where environment_id = $1 and name = 'APP_NAME'`, env).Scan(&forApp); err != nil {
		t.Fatal(err)
	}
	if !forApp {
		t.Fatalf("the restored app lost the Add an app mark on APP_NAME")
	}
	if v, _ := variables.ValueOf(ctx, x.pool, x.d.Box, x.ws, ids["notes"], "API_TOKEN"); v != "" {
		t.Fatalf("the secret's value came back: %q", v)
	}
	var required string
	_ = x.pool.QueryRow(ctx, `select coalesce(settings->>'requiredVars', '') from services where id = $1`, ids["notes"]).Scan(&required)
	if !strings.Contains(required, "API_TOKEN") {
		t.Fatalf("notes' required variables = %s", required)
	}
	// The data: the files into the new app's volume, the database into the
	// new database, from the deleted app's own restore points.
	var files, data *proto.Job
	x.f.mu.Lock()
	for i, j := range x.f.sent {
		if j.Kind != proto.JobBackupRestore || j.Backup.Into == nil {
			continue
		}
		if j.Backup.Into.Database != nil {
			data = &x.f.sent[i]
		} else if len(j.Backup.Into.Volumes) > 0 {
			files = &x.f.sent[i]
		}
	}
	x.f.mu.Unlock()
	if files == nil || files.Backup.SnapshotID != x.points["notes/volumes"] ||
		files.Backup.Into.Volumes[deploys.VolumeName(x.env, "data")] != deploys.VolumeName(env, "data") {
		t.Fatalf("files restore = %+v", files)
	}
	if data == nil || data.Backup.SnapshotID != x.points["notes-db/database"] || data.Backup.Into.Database.ServiceID != ids["notes-db"].String() ||
		data.Backup.Into.Database.Engine != "postgres" || data.Backup.Into.Database.User != "notes" || data.Backup.Into.Database.Name != "notes" {
		t.Fatalf("database restore = %+v", data)
	}
	// The database starts before its data goes in; the apps wait for their
	// secret to be set.
	if len(x.deployed) == 0 || !slices.Equal(x.deployed[0], []uuid.UUID{ids["notes-db"]}) {
		t.Fatalf("deploys = %v", x.deployed)
	}
	for _, dep := range x.deployed {
		if slices.Contains(dep, ids["notes"]) {
			t.Fatalf("notes deployed before its secret was set: %v", x.deployed)
		}
	}
	d = x.deleted(t)
	if d == nil || d.Restore == nil || d.Restore.State != "ready" || d.Restore.ProjectID == nil || *d.Restore.ProjectID != project {
		t.Fatalf("deleted app after restore = %+v", d)
	}
	if !strings.Contains(d.Restore.Detail, "API_TOKEN") {
		t.Fatalf("restore detail %q does not name the secret to set", d.Restore.Detail)
	}
	if a := x.activity(t, "backup.deleted.restore"); len(a) == 0 {
		t.Fatal("no Activity for the restore")
	}
}

func TestRestoreDeletedAppNeverTakesAUsedName(t *testing.T) {
	x := newDeletedWorld(t)
	x.deleteShop(t, false)
	d := x.deleted(t)
	if _, err := x.exec(t, owner, "project.create", map[string]any{"name": "Shop"}); err != nil {
		t.Fatal(err)
	}
	_, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": d.ID, "name": "shop"})
	if err == nil || !strings.Contains(err.Error(), "another name") {
		t.Fatalf("restore under a used name: %v", err)
	}
	if _, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": d.ID, "name": "Shop restored"}); err != nil {
		t.Fatal(err)
	}
	x.d.WaitRestores()
}

func TestDeletedAppBackupsGoAfter30DaysAndOnlyThem(t *testing.T) {
	x := newDeletedWorld(t)
	// One of Shop's points is kept for good: retention never forgets it,
	// so it goes by name.
	var keptSnap string
	if err := x.pool.QueryRow(context.Background(), `update backup_runs set kept = true where id = (
		select id from backup_runs where service_id = $1 and status = 'succeeded' order by finished_at limit 1) returning snapshot_id`, x.notes).Scan(&keptSnap); err != nil {
		t.Fatal(err)
	}
	x.deleteShop(t, false)
	blogBefore := x.runs(t, x.blog)
	x.tick(t, x.now.Add(30*24*time.Hour+time.Minute))
	tags, names := x.forgotten()
	if !sameSet(tags, x.shopTags(t)) || slices.Contains(tags, "service:"+x.blog.String()) {
		t.Fatalf("forgot the parts %v, want exactly Shop's %v", tags, x.shopTags(t))
	}
	if !slices.Equal(names, []string{keptSnap}) {
		t.Fatalf("forgot by name %v, want only the point kept for good %s", names, keptSnap)
	}
	if d := x.deleted(t); d != nil {
		t.Fatalf("still listed after its backups went: %+v", d)
	}
	for _, r := range blogBefore {
		var snap string
		_ = x.pool.QueryRow(context.Background(), `select snapshot_id from backup_runs where id = $1`, r.ID).Scan(&snap)
		if snap != r.SnapshotID {
			t.Fatalf("Blog's point %s changed: %q -> %q", r.ID, r.SnapshotID, snap)
		}
	}
	a := x.activity(t, "backup.deleted.removed")
	if len(a) != 1 || !strings.Contains(a[0].Summary, "Shop") || !strings.Contains(a[0].Summary, "30 days") {
		t.Fatalf("activity = %+v", a)
	}
	// Removed once: a later tick sends nothing more.
	n, m := x.forgotten()
	x.tick(t, x.now.Add(time.Hour))
	if n2, m2 := x.forgotten(); len(n2) != len(n) || len(m2) != len(m) {
		t.Fatal("the removal ran twice")
	}
	_, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": x.project, "name": "Shop"})
	if err == nil {
		t.Fatal("restored after its backups were removed")
	}
}

func TestDeleteBackupsNowRemovesThemAtOnce(t *testing.T) {
	x := newDeletedWorld(t)
	out := x.deleteShop(t, true)
	if out["backupsKeptUntil"] != nil {
		t.Fatalf("output = %v", out)
	}
	if a := x.activity(t, "project.delete"); len(a) != 1 || !strings.Contains(a[0].Summary, "are being deleted") {
		t.Fatalf("activity = %+v", a)
	}
	x.tick(t, x.now.Add(time.Minute))
	if tags, _ := x.forgotten(); !sameSet(tags, x.shopTags(t)) {
		t.Fatalf("forgot the parts %v, want %v", tags, x.shopTags(t))
	}
	if d := x.deleted(t); d != nil {
		t.Fatalf("still listed: %+v", d)
	}
	a := x.activity(t, "backup.deleted.removed")
	if len(a) != 1 || !strings.Contains(a[0].Summary, "as asked") {
		t.Fatalf("activity = %+v", a)
	}
	// The storage frees their space in the next round, not at its weekly
	// clean-up: the removal ran beside this one (#2232).
	x.tick(t, x.now.Add(time.Minute))
	var pruned *time.Time
	_ = x.pool.QueryRow(context.Background(), `select pruned_at from backup_storages where id = $1`, x.st).Scan(&pruned)
	if pruned == nil || !pruned.Equal(x.now) {
		t.Fatalf("pruned at %v, want %v", pruned, x.now)
	}
}

func TestDeleteWaitsForAServerToRemoveBackups(t *testing.T) {
	x := newDeletedWorld(t)
	x.deleteShop(t, true)
	x.f.mu.Lock()
	x.f.online[x.server] = false
	x.f.mu.Unlock()
	x.tick(t, x.now.Add(time.Minute))
	if d := x.deleted(t); d == nil || d.State != "removing" {
		t.Fatalf("with no server online: %+v", d)
	}
	x.f.mu.Lock()
	x.f.online[x.server] = true
	x.f.mu.Unlock()
	x.tick(t, x.now.Add(time.Minute))
	if d := x.deleted(t); d != nil {
		t.Fatalf("still listed once a server is back: %+v", d)
	}
}

func TestBucketMapNamesDeletedAppUntilItsBackupsGo(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	st, err := backups.GetStorage(ctx, x.pool, x.ws, x.st)
	if err != nil {
		t.Fatal(err)
	}
	readme := func() string {
		files, err := backups.MapFiles(ctx, x.pool, x.ws, st, x.getNow())
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f.Key == "stackstead/"+x.ws.String()+"/README.txt" {
				return string(f.Body)
			}
		}
		t.Fatal("no README")
		return ""
	}
	readme() // remembers what the map lists
	x.deleteShop(t, false)
	r := readme()
	if !strings.Contains(r, x.notes.String()) || !strings.Contains(r, "kept until 2026-12-17") {
		t.Fatalf("README after delete:\n%s", r)
	}
	x.tick(t, x.now.Add(30*24*time.Hour+time.Minute))
	r = readme()
	if strings.Contains(r, x.notes.String()) || strings.Contains(r, x.db.String()) {
		t.Fatalf("README still names Shop after its backups went:\n%s", r)
	}
	if !strings.Contains(r, x.blog.String()) {
		t.Fatalf("README lost Blog:\n%s", r)
	}
}

func TestDeleteWithoutBackupsKeepsNothing(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	var project uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select project_id from environments where id = $1`, w.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	out, err := w.exec(t, owner, "project.delete", map[string]any{"projectId": project, "withParts": true})
	if err != nil {
		t.Fatal(err)
	}
	if out["backupsKeptUntil"] != nil {
		t.Fatalf("kept backups it never had: %v", out)
	}
	list, _ := backups.DeletedApps(context.Background(), w.pool, w.ws, owner)
	if len(list) != 0 {
		t.Fatalf("listed = %+v", list)
	}
}

func TestDeveloperCannotRestoreDeletedApp(t *testing.T) {
	x := newDeletedWorld(t)
	x.deleteShop(t, false)
	list, err := backups.DeletedApps(context.Background(), x.pool, x.ws, developer)
	if err != nil || len(list) != 1 {
		t.Fatalf("developer sees %+v, %v", list, err)
	}
	if _, err := x.exec(t, developer, "backup.deleted.restore", map[string]any{"id": list[0].ID, "name": "Shop"}); err == nil {
		t.Fatal("a developer restored a deleted app")
	}
}

// #1174: a restore copy's runs are not kept with a deleted app, so the
// number of restore points the delete reports leaves them out too.
func TestDeletedAppCountLeavesOutRestoreCopies(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	cp := uuid.Must(uuid.NewV7())
	if _, err := x.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
		values ($1, $2, $3, 'app', 'notes-copy', 'ghcr.io/org/notes', 'v1', '{"port":3000}', $4)`, cp, x.ws, x.env, x.notes); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, snapshot_id, bytes, finished_at)
		values ($1, $2, $3, $4, 'volumes', 'succeeded', 'abcdef0123456789', 10, now())`, uuid.Must(uuid.NewV7()), x.ws, cp, x.st); err != nil {
		t.Fatal(err)
	}
	on, err := backups.KeptOnDelete(ctx, x.pool, x.ws, owner, x.project, x.getNow())
	if err != nil {
		t.Fatal(err)
	}
	out := x.deleteShop(t, false)
	d := x.deleted(t)
	if d == nil {
		t.Fatal("Shop is not listed")
	}
	if fmt.Sprint(out["backupsKept"]) != fmt.Sprint(d.Points) || on.Points != d.Points {
		t.Fatalf("delete said %v restore points (dialog %d), but %d are kept", out["backupsKept"], on.Points, d.Points)
	}
	a := x.activity(t, "project.delete")
	if len(a) != 1 || !strings.Contains(a[0].Summary, fmt.Sprintf("(%d restore points)", d.Points)) {
		t.Fatalf("activity = %+v, want %d restore points", a, d.Points)
	}
}

// lateBackup starts a backup of notes and holds it at the helper until the
// returned func is called, which lets it finish and waits for its result.
func (x *deletedWorld) lateBackup(t *testing.T) (finish func()) {
	t.Helper()
	ctx := context.Background()
	x.f.gate = make(chan struct{})
	before := x.f.backups.Load()
	if _, err := x.exec(t, owner, "backup.run", map[string]any{"serviceId": x.notes}); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for x.f.backups.Load() == before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if x.f.backups.Load() == before {
		t.Fatal("the backup did not start")
	}
	return func() {
		close(x.f.gate)
		x.s.Wait()
		x.f.gate = nil
	}
}

// lastBackupSnapshot is the restore point the last backup job made.
func (x *deletedWorld) lastBackupSnapshot(t *testing.T) (snap string, at int) {
	t.Helper()
	x.f.mu.Lock()
	defer x.f.mu.Unlock()
	for i, j := range x.f.sent {
		if j.Kind == proto.JobBackup {
			snap, at = strings.ReplaceAll(j.ID, "-", ""), i
		}
	}
	if snap == "" {
		t.Fatal("no backup job")
	}
	return snap, at
}

// #1174 (#1170 item 2): with "Delete its backups now", a backup of one of the
// app's parts that was running during the delete finishes after the removal
// forgot the parts' points. That late restore point is removed too.
func TestDeleteNowRemovesALateBackup(t *testing.T) {
	x := newDeletedWorld(t)
	finish := x.lateBackup(t)
	x.deleteShop(t, true)
	x.tick2(t, x.now.Add(time.Minute)) // the removal, while the backup still runs
	finish()
	snap, at := x.lastBackupSnapshot(t)
	x.tick(t, x.now.Add(2*time.Minute))
	notes := "service:" + x.notes.String()
	x.f.mu.Lock()
	gone := false
	for _, j := range x.f.sent[at+1:] {
		if j.Kind != proto.JobBackupForget || j.Backup == nil {
			continue
		}
		if slices.Contains(j.Backup.ForgetIDs, snap) ||
			(j.Backup.Keep != nil && *j.Backup.Keep == (proto.Retention{}) && slices.Contains(j.Backup.Tags, notes)) {
			gone = true
		}
	}
	x.f.mu.Unlock()
	if !gone {
		t.Fatalf("the late restore point %s of notes was never removed", snap)
	}
	if d := x.deleted(t); d != nil {
		t.Fatalf("still listed: %+v", d)
	}
}

// #1174: a backup running while the app is deleted with its backups kept
// is kept with them, restorable and removed with the rest.
func TestDeleteKeepsALateBackup(t *testing.T) {
	x := newDeletedWorld(t)
	before := len(x.all)
	finish := x.lateBackup(t)
	x.deleteShop(t, false)
	finish()
	snap, _ := x.lastBackupSnapshot(t)
	var n int
	if err := x.pool.QueryRow(context.Background(), `select count(*) from deleted_app_points where snapshot_id = $1 and service_id = $2`, snap, x.notes).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("the late restore point %s is not kept with the deleted app", snap)
	}
	if d := x.deleted(t); d == nil || d.Points != before+1 {
		t.Fatalf("deleted app = %+v, want %d points", d, before+1)
	}
}

// tick2 runs one scheduler tick without waiting for runs still going.
func (x *deletedWorld) tick2(t *testing.T, at time.Time) {
	t.Helper()
	x.setNow(at)
	if err := x.s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// #1181 review: a late restore point of an app that kept nothing is
// forgotten by name; when that fails (no server could do it then), it is
// tried again with the storage's next prune, so no orphan stays.
func TestLateBackupOfAnAppThatKeptNothingIsForgottenLater(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	var project uuid.UUID
	if err := x.pool.QueryRow(ctx, `select project_id from environments where id = $1`, x.env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	x.f.gate = make(chan struct{})
	if _, err := x.exec(t, owner, "backup.run", map[string]any{"serviceId": x.app}); err != nil {
		t.Fatal(err)
	}
	x.setNow(at(2, 0))
	if err := x.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); x.f.backups.Load() == 0 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := x.exec(t, owner, "project.delete", map[string]any{"projectId": project, "withParts": true}); err != nil {
		t.Fatal(err)
	}
	// The forget of the late point fails once.
	failed := 0
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupForget && len(j.Backup.ForgetIDs) > 0 && failed == 0 {
			failed++
			return proto.JobResult{ID: j.ID, Message: "the bucket could not be reached"}, true
		}
		return proto.JobResult{}, false
	}
	close(x.f.gate)
	x.s.Wait()
	x.f.gate = nil
	var snap string
	x.f.mu.Lock()
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackup {
			snap = strings.ReplaceAll(j.ID, "-", "")
		}
	}
	x.f.mu.Unlock()
	if failed != 1 {
		t.Fatalf("the late point's forget was tried %d times, want 1 failure first", failed)
	}
	x.tick(t, at(2, 5))
	x.f.mu.Lock()
	tries := 0
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackupForget && j.Backup != nil && slices.Contains(j.Backup.ForgetIDs, snap) {
			tries++
		}
	}
	x.f.mu.Unlock()
	if tries < 2 {
		t.Fatalf("the late point %s was forgotten %d times, want it tried again after the failure", snap, tries)
	}
}

// Security review of #1183: late restore points are forgotten one by one,
// and one restic no longer has (its first forget went through, its answer
// was lost) counts as gone, so it never holds up the others.
func TestLateForgetsGoOneByOne(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	gone, kept := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	for _, n := range []string{gone, kept} {
		if _, err := x.pool.Exec(ctx, `insert into late_forgets (storage_id, workspace_id, snapshot_id) values ($1, $2, $3)`, x.st, x.ws, n); err != nil {
			t.Fatal(err)
		}
	}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupForget && slices.Contains(j.Backup.ForgetIDs, gone) {
			return proto.JobResult{ID: j.ID, Message: "Fatal: no matching ID found for prefix \"" + gone + "\""}, true
		}
		return proto.JobResult{}, false
	}
	x.tick(t, at(2, 0))
	var left int
	_ = x.pool.QueryRow(ctx, `select count(*) from late_forgets`).Scan(&left)
	if left != 0 {
		t.Fatalf("%d late restore points still listed, want none", left)
	}
	x.f.mu.Lock()
	defer x.f.mu.Unlock()
	asked := 0
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackupForget && j.Backup != nil && slices.Contains(j.Backup.ForgetIDs, kept) {
			asked++
		}
	}
	if asked != 1 {
		t.Fatalf("%s was forgotten %d times, want once", kept, asked)
	}
}

// heldForgets holds every forget by name until release is closed.
type heldForgets struct {
	*fleet
	held    chan struct{} // one value per forget that reached it
	release chan struct{}
}

func (h *heldForgets) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, log func(proto.JobLog)) (proto.JobResult, error) {
	if j.Kind == proto.JobBackupForget && j.Backup != nil && len(j.Backup.ForgetIDs) > 0 {
		h.held <- struct{}{}
		select {
		case <-h.release:
		case <-ctx.Done():
			return proto.JobResult{}, ctx.Err()
		}
	}
	return h.fleet.RunJob(ctx, server, j, log)
}

// #1184: late restore points are forgotten with their storage's prune, off
// the tick, so a slow helper holds that prune but never the tick.
func TestHeldLateForgetDoesNotHoldTheTick(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	snap := strings.Repeat("ab", 16)
	if _, err := x.pool.Exec(ctx, `insert into late_forgets (storage_id, workspace_id, snapshot_id) values ($1, $2, $3)`, x.st, x.ws, snap); err != nil {
		t.Fatal(err)
	}
	h := &heldForgets{fleet: x.f, held: make(chan struct{}, 4), release: make(chan struct{})}
	x.d.Jobs = h
	x.setNow(at(2, 0))
	done := make(chan error, 1)
	go func() { done <- x.s.Tick(ctx) }()
	select {
	case <-h.held:
	case <-time.After(10 * time.Second):
		t.Fatal("the late restore point was never forgotten")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		close(h.release)
		t.Fatal("the tick waited for a held forget")
	}
	close(h.release)
	x.s.Wait()
	var left int
	_ = x.pool.QueryRow(ctx, `select count(*) from late_forgets`).Scan(&left)
	if left != 0 {
		t.Fatalf("%d late restore points left after the held forget ended", left)
	}
}

// #1208 review: a shutdown does not wait for held late forgets; the prune
// they come before is made due again for the next start.
func TestShutdownDoesNotWaitForLateForgets(t *testing.T) {
	x := newSched(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := x.pool.Exec(ctx, `insert into late_forgets (storage_id, workspace_id, snapshot_id) values ($1, $2, $3)`, x.st, x.ws, strings.Repeat("cd", 16)); err != nil {
		t.Fatal(err)
	}
	h := &heldForgets{fleet: x.f, held: make(chan struct{}, 4), release: make(chan struct{})}
	defer close(h.release)
	x.d.Jobs = h
	x.setNow(at(2, 0))
	if err := x.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.held:
	case <-time.After(10 * time.Second):
		t.Fatal("the late restore point was never forgotten")
	}
	cancel()
	waited := make(chan struct{})
	go func() { x.s.Wait(); close(waited) }()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("the shutdown waited for a held late forget")
	}
	var pruned *time.Time
	_ = x.pool.QueryRow(context.Background(), `select pruned_at from backup_storages where id = $1`, x.st).Scan(&pruned)
	if pruned != nil {
		t.Fatalf("pruned at %v, want the prune due again", pruned)
	}
}

// #1179: an app deleted right after a volumes backup is recorded keeps that
// restore point's volume names: they are written with the run's end, in
// one statement, so no moment exists where the run is done without them.
func TestDeleteRightAfterAVolumesBackupKeepsItsVolumes(t *testing.T) {
	x := newDeletedWorld(t)
	var once sync.Once
	var run uuid.UUID
	var delErr error
	x.s.SetAfterRecorded(func(r backups.Run) {
		if r.ServiceID != x.notes || r.Part != backups.PartVolumes {
			return
		}
		once.Do(func() {
			run = r.ID
			// Not deleteShop: t.Fatal may not run off the test's goroutine.
			_, delErr = x.exec(t, owner, "project.delete", map[string]any{"projectId": x.project, "withParts": true, "deleteBackups": false})
		})
	})
	if _, err := x.exec(t, owner, "backup.run", map[string]any{"serviceId": x.notes}); err != nil {
		t.Fatal(err)
	}
	x.tick(t, x.now.Add(time.Minute))
	if run == uuid.Nil {
		t.Fatal("no volumes backup of notes was recorded")
	}
	if delErr != nil {
		t.Fatalf("deleting Shop: %v", delErr)
	}
	var vols []string
	if err := x.pool.QueryRow(context.Background(), `select volumes from deleted_app_points where id = $1`, run).Scan(&vols); err != nil {
		t.Fatal(err)
	}
	if len(vols) == 0 {
		t.Fatal("the restore point kept with the deleted app has no volume names")
	}
}

// #1169: a restore point that retention removed is no longer counted or
// offered with the deleted app it belonged to.
func TestRetentionForgottenPointLeavesTheDeletedApp(t *testing.T) {
	x := newDeletedWorld(t)
	x.deleteShop(t, false)
	before := x.deleted(t)
	if before == nil {
		t.Fatal("Shop is not listed")
	}
	gone := x.points["notes/volumes"]
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{
				SnapshotIDs: map[string]string{j.Backup.Parts[0]: strings.ReplaceAll(j.ID, "-", "")},
				Forgotten:   []string{gone},
			}}, true
		}
		return proto.JobResult{}, false
	}
	if _, err := x.exec(t, owner, "backup.run", map[string]any{"serviceId": x.blog}); err != nil {
		t.Fatal(err)
	}
	x.tick(t, x.now.Add(time.Minute))
	var left int
	if err := x.pool.QueryRow(context.Background(), `select count(*) from deleted_app_points where snapshot_id = $1`, gone).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if after := x.deleted(t); left != 0 || after == nil || after.Points != before.Points-1 {
		t.Fatalf("after retention removed %s: %d rows left, app = %+v (was %d points)", gone, left, after, before.Points)
	}
}

// #1170: a point kept for good whose recorded name is out of date (restic
// renamed it and the name was never read back) is still removed with the
// app: the removal forgets everything with the parts' tags, and a name
// restic no longer knows counts as gone, so the app does not stay
// "removing".
func TestDeleteNowWithAStalePinnedNameFinishes(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	stale := x.points["notes/volumes"]
	if _, err := x.pool.Exec(ctx, `update backup_runs set kept = true where snapshot_id = $1`, stale); err != nil {
		t.Fatal(err)
	}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupForget && slices.Contains(j.Backup.ForgetIDs, stale) {
			return proto.JobResult{ID: j.ID, Message: `Fatal: no matching ID found for prefix "` + stale + `"`}, true
		}
		return proto.JobResult{}, false
	}
	x.deleteShop(t, true)
	x.tick(t, x.now.Add(time.Minute))
	all := false
	x.f.mu.Lock()
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackupForget && j.Backup != nil && j.Backup.All && sameSet(j.Backup.Tags, x.shopTags(t)) {
			all = true
		}
	}
	x.f.mu.Unlock()
	if !all {
		t.Fatal("the removal did not forget everything with Shop's part tags")
	}
	if d := x.deleted(t); d != nil {
		t.Fatalf("still listed after a stale name: %+v", d)
	}
	var left int
	_ = x.pool.QueryRow(ctx, `select count(*) from deleted_app_points where snapshot_id = $1`, stale).Scan(&left)
	if left != 0 {
		t.Fatalf("the stale pinned name is still recorded")
	}
}

// #1213 review: any other failure of the forget by name (the bucket could
// not be read) keeps the deleted app being removed, with its records, so
// the next tick tries again and no point is left behind unrecorded.
func TestDeleteNowKeepsRemovingAfterAnotherFailure(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	pinned := x.points["notes/volumes"]
	if _, err := x.pool.Exec(ctx, `update backup_runs set kept = true where snapshot_id = $1`, pinned); err != nil {
		t.Fatal(err)
	}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupForget && slices.Contains(j.Backup.ForgetIDs, pinned) {
			return proto.JobResult{ID: j.ID, Message: "Fatal: failed to load snapshot " + pinned[:8] + ": connection reset by peer"}, true
		}
		return proto.JobResult{}, false
	}
	x.deleteShop(t, true)
	x.tick(t, x.now.Add(time.Minute))
	if d := x.deleted(t); d == nil || d.State != "removing" {
		t.Fatalf("deleted app = %+v, want it still being removed", d)
	}
	var left int
	_ = x.pool.QueryRow(ctx, `select count(*) from deleted_app_points where snapshot_id = $1`, pinned).Scan(&left)
	if left != 1 {
		t.Fatalf("the pinned point's record was dropped after a failed forget")
	}
}

// #1257: a revived app keeps which database each link is: the first linked
// keeps DATABASE_URL, though all are linked again at once.
func TestRestoreDeletedAppKeepsTheOrderOfLinks(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	// analytics-db sorts first by name, but is linked after notes-db.
	analytics := uuid.Must(uuid.NewV7())
	if _, err := x.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings)
		values ($1, $2, $3, 'database', 'analytics-db', 'postgres', '18', '{"database":{"engine":"postgres","version":"18","user":"a","dbName":"a"}}')`, analytics, x.ws, x.env); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `insert into database_links (database_id, service_id, created_at) values ($1, $2, now() + interval '1 second')`, analytics, x.notes); err != nil {
		t.Fatal(err)
	}
	x.deleteShop(t, false)
	d := x.deleted(t)
	out, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": d.ID, "name": "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	x.d.WaitRestores()
	var first string
	if err := x.pool.QueryRow(ctx, `select d.name from database_links l join services d on d.id = l.database_id join services a on a.id = l.service_id
		join environments e on e.id = a.environment_id where e.project_id = $1 and a.name = 'notes' order by l.created_at, d.name limit 1`, out["projectId"]).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if first != "notes-db" {
		t.Fatalf("first link = %s, want notes-db, as in the deleted app", first)
	}
}

// Review of #1276: an app brought back keeps the part its release step runs
// in.
func TestRestoreDeletedAppKeepsTheReleasePart(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	var env uuid.UUID
	_ = x.pool.QueryRow(ctx, `select environment_id from services where id = $1`, x.notes).Scan(&env)
	gid := uuid.New()
	if _, err := x.pool.Exec(ctx, `insert into deploy_groups (id, workspace_id, environment_id, name, release_command, release_part) values ($1, $2, $3, 'shop', '{npm,run,migrate}', 'notes')`,
		gid, x.ws, env); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update services set group_id = $1 where id = $2`, gid, x.notes); err != nil {
		t.Fatal(err)
	}
	x.deleteShop(t, false)
	d := x.deleted(t)
	out, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": d.ID, "name": "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	x.d.WaitRestores()
	var part string
	if err := x.pool.QueryRow(ctx, `select coalesce(g.release_part, '') from deploy_groups g join environments e on e.id = g.environment_id where e.project_id = $1`,
		out["projectId"].(uuid.UUID)).Scan(&part); err != nil {
		t.Fatal(err)
	}
	if part != "notes" {
		t.Fatalf("release part = %q, want notes", part)
	}
}

// #1306 step 1: an app brought back keeps which copy was production, even
// when that is not its oldest copy.
func TestRestoreDeletedAppKeepsWhichCopyIsProduction(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	staging := uuid.Must(uuid.NewV7())
	if _, err := x.pool.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id, created_at)
		values ($1, $2, $3, 'live', $4, now() + interval '1 hour')`, staging, x.ws, x.project, x.server); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update projects set production_env_id = $2 where id = $1`, x.project, staging); err != nil {
		t.Fatal(err)
	}
	x.deleteShop(t, false)
	d := x.deleted(t)
	out, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": d.ID, "name": "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	x.d.WaitRestores()
	var name string
	if err := x.pool.QueryRow(ctx, `select e.name from projects p join environments e on e.id = p.production_env_id
		where p.id = $1`, out["projectId"]).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "live" {
		t.Fatalf("production after the restore = %q, want live, as in the deleted app", name)
	}
}

// Review of #96: a MariaDB or MySQL link's databases come back with the
// app, so its user is granted on its own data, not a new empty database.
func TestRestoreDeletedAppKeepsTheLinksDatabases(t *testing.T) {
	x := newDeletedWorld(t)
	ctx := context.Background()
	// #1618: and its mark that it reads WordPress's names.
	if _, err := x.pool.Exec(ctx, `update database_links set databases = '{shop_web,shop_extra}', wordpress_names = true where service_id = $1`, x.notes); err != nil {
		t.Fatal(err)
	}
	x.deleteShop(t, false)
	d := x.deleted(t)
	out, err := x.exec(t, admin, "backup.deleted.restore", map[string]any{"id": d.ID, "name": "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	x.d.WaitRestores()
	var dbs []string
	var kept, wpNames bool
	if err := x.pool.QueryRow(ctx, `select l.databases, l.databases_kept, l.wordpress_names from database_links l join services a on a.id = l.service_id
		join environments e on e.id = a.environment_id where e.project_id = $1 and a.name = 'notes'`, out["projectId"]).Scan(&dbs, &kept, &wpNames); err != nil {
		t.Fatal(err)
	}
	// Kept on purpose: its user is granted on them as they are.
	if len(dbs) != 2 || dbs[0] != "shop_web" || dbs[1] != "shop_extra" || !kept {
		t.Fatalf("databases = %v kept %v, want [shop_web shop_extra], kept", dbs, kept)
	}
	if !wpNames {
		t.Fatal("the link lost its mark that the app reads WordPress's names")
	}
}
