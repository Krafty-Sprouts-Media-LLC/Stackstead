// Tests for restoring into test copies: an app and its linked database are
// copied together onto a network of their own, the copies are hidden
// everywhere, the address has a password shown once, checks run, and an
// untouched copy goes after 24 hours.
package backups_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// restoreWorld is a scheduler world with an app (notes, with a volume) and
// its linked PostgreSQL database (notes-db), both deployed and backed up.
type restoreWorld struct {
	*sched
	notes, db uuid.UUID
	mu        sync.Mutex
	pushed    []uuid.UUID
}

func newRestoreWorld(t *testing.T) *restoreWorld {
	t.Helper()
	x := newSched(t)
	r := &restoreWorld{sched: x}
	ctx := context.Background()
	s, err := x.exec(t, owner, "service.create", map[string]any{"environmentId": x.env, "kind": "app", "name": "notes",
		"image": "ghcr.io/org/notes", "tag": "v1", "settings": map[string]any{"port": 3000, "volumes": []map[string]any{{"name": "data", "path": "/data"}}}})
	if err != nil {
		t.Fatal(err)
	}
	r.notes = s["id"].(uuid.UUID)
	// A connected server has a public address, so copies get a temporary one.
	if _, err := x.pool.Exec(ctx, `update servers set public_ip = '203.0.113.7' where id = $1`, x.server); err != nil {
		t.Fatal(err)
	}
	r.db = uuid.Must(uuid.NewV7())
	if _, err := x.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings)
		values ($1, $2, $3, 'database', 'notes-db', 'postgres', '18', '{"database":{"engine":"postgres","version":"18","user":"notes","dbName":"notes"}}')`, r.db, x.ws, x.env); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, r.db, r.notes); err != nil {
		t.Fatal(err)
	}
	vol := deploys.VolumeName(x.env, "data")
	dbVol := deploys.VolumeName(x.env, "pgdata")
	for _, ds := range []proto.DesiredService{
		{ID: r.notes.String(), Name: "notes", Image: "ghcr.io/org/notes:v1", Network: deploys.NetworkName(x.env), Aliases: []string{"notes"},
			Env: map[string]string{"DATABASE_URL": "postgres://app:pw@notes-db:5432/app"}, Volumes: []proto.Mount{{Volume: vol, Path: "/data"}}, Replicas: 1},
		{ID: r.db.String(), Name: "notes-db", Image: "postgres:18", Network: deploys.NetworkName(x.env), Aliases: []string{"notes-db"},
			Env: map[string]string{"POSTGRES_PASSWORD": "pw"}, Volumes: []proto.Mount{{Volume: dbVol, Path: "/var/lib/postgresql/data"}}, Replicas: 1},
	} {
		if err := deploys.SaveRunning(ctx, x.pool, x.d.Box, x.ws, uuid.MustParse(ds.ID), ds); err != nil {
			t.Fatal(err)
		}
	}
	x.d.Push = func(_ context.Context, server uuid.UUID) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.pushed = append(r.pushed, server)
		return nil
	}
	// Every copy the server is told to run is running and healthy.
	x.d.Actual = func(uuid.UUID) (proto.Actual, bool) {
		var a proto.Actual
		rows, _ := x.pool.Query(context.Background(), `select id from services where restore_of is not null`)
		for rows.Next() {
			var id uuid.UUID
			_ = rows.Scan(&id)
			a.Services = append(a.Services, proto.ActualService{ID: id.String(), Containers: []proto.ContainerState{{ServiceID: id.String(), State: "running"}}})
		}
		rows.Close()
		return a, true
	}
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore {
			res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}
			if j.Backup.Into != nil && j.Backup.Into.Database != nil {
				res.Backup.Tables = []proto.Count{{Name: "orders", N: 3}}
			}
			return res, true
		}
		return proto.JobResult{}, false
	}
	for i := range 8 {
		x.tick(t, at(2, i))
	}
	return r
}

func (r *restoreWorld) start(t *testing.T, in map[string]any) map[string]any {
	t.Helper()
	if in["serviceId"] == nil {
		in["serviceId"] = r.notes
	}
	in["storageId"] = r.st
	in["at"] = r.now
	out, err := r.exec(t, developer, "backup.restore.start", in)
	if err != nil {
		t.Fatal(err)
	}
	r.d.WaitRestores()
	return out
}

func (r *restoreWorld) restore(t *testing.T, id uuid.UUID) backups.Restore {
	t.Helper()
	got, err := backups.GetRestore(context.Background(), r.pool, r.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRestoreStartsCopiesAndChecks(t *testing.T) {
	r := newRestoreWorld(t)
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	got := r.restore(t, out["id"].(uuid.UUID))
	if got.State != "ready" || len(got.Copies) != 2 {
		t.Fatalf("restore = %+v", got)
	}
	var restores []proto.Job
	for _, j := range r.f.sent {
		if j.Kind == proto.JobBackupRestore {
			restores = append(restores, j)
		}
	}
	if len(restores) != 2 {
		t.Fatalf("restore jobs = %d", len(restores))
	}
	vol := deploys.VolumeName(r.env, "data")
	if to := restores[0].Backup.Into.Volumes[vol]; !strings.HasPrefix(to, vol+"-r") {
		t.Fatalf("files go into %q", to)
	}
	if db := restores[1].Backup.Into.Database; db == nil || db.ServiceID != got.Copies[r.db.String()] || db.Engine != "postgres" || db.User != "notes" || db.Name != "notes" {
		t.Fatalf("database restore = %+v", restores[1].Backup.Into)
	}
	// The live database rides along, so the helper makes the dump's own
	// roles with their passwords (#808).
	if live := restores[1].Backup.Database; live == nil || live.ServiceID != r.db.String() || live.Engine != "postgres" || live.User != "notes" || live.Name != "notes" {
		t.Fatalf("database restore's live database = %+v", live)
	}
	if len(r.pushed) == 0 {
		t.Fatal("the server was not told to run the copies")
	}
	checks := map[string]backups.Check{}
	for _, c := range got.Checks {
		checks[c.Name] = c
	}
	if c := checks["notes starts and passes its health check"]; !c.OK {
		t.Fatalf("checks = %+v", got.Checks)
	}
	if c := checks["notes-db restored without errors"]; !c.OK || !strings.Contains(c.Detail, "orders: 3") {
		t.Fatalf("checks = %+v", got.Checks)
	}
	if !strings.HasPrefix(got.Address, "notes-restore-") || !strings.HasSuffix(got.Address, ".203-0-113-7.sslip.io") || got.Username != "restore" {
		t.Fatalf("address %q user %q", got.Address, got.Username)
	}
}

func TestAppCopyReachesDatabaseCopyOnly(t *testing.T) {
	r := newRestoreWorld(t)
	ctx := context.Background()
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	id := out["id"].(uuid.UUID)
	got := r.restore(t, id)
	app, _ := deploys.RunningOf(ctx, r.pool, r.d.Box, uuid.MustParse(got.Copies[r.notes.String()]))
	db, _ := deploys.RunningOf(ctx, r.pool, r.d.Box, uuid.MustParse(got.Copies[r.db.String()]))
	if app == nil || db == nil {
		t.Fatal("the copies have no running spec")
	}
	net := deploys.RestoreNetwork(id)
	if app.Network != net || db.Network != net || app.Network == deploys.NetworkName(r.env) {
		t.Fatalf("networks: app %q db %q", app.Network, db.Network)
	}
	if db.Aliases[0] != "notes-db" || app.Env["DATABASE_URL"] != "postgres://app:pw@notes-db:5432/app" || db.Env["POSTGRES_PASSWORD"] != "pw" {
		t.Fatalf("app %+v db %+v", app, db)
	}
	if app.Schedule != "" || len(app.Ports) != 0 {
		t.Fatalf("app copy = %+v", app)
	}
	var deps int
	_ = r.pool.QueryRow(ctx, `select count(*) from deployments where $1 = any(service_ids)`, uuid.MustParse(got.Copies[r.notes.String()])).Scan(&deps)
	if deps != 0 {
		t.Fatal("a copy was deployed (it would run release steps)")
	}
}

func TestCopyHiddenEverywhere(t *testing.T) {
	r := newRestoreWorld(t)
	ctx := context.Background()
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	got := r.restore(t, out["id"].(uuid.UUID))
	cp := uuid.MustParse(got.Copies[r.notes.String()])
	list, _ := services.InEnvironment(ctx, r.pool, r.ws, r.env)
	for _, s := range list {
		if s.ID == cp {
			t.Fatal("the copy is in the environment's services")
		}
	}
	cov, _ := backups.Coverage(ctx, r.pool, r.ws, owner, r.now)
	for _, c := range cov {
		if c.ServiceID == cp {
			t.Fatal("the copy has coverage")
		}
	}
	if at, _ := backups.AttachmentOf(ctx, r.pool, cp); at != nil {
		t.Fatal("the copy follows a policy")
	}
}

func TestCopyAddressHasBasicAuth(t *testing.T) {
	r := newRestoreWorld(t)
	ctx := context.Background()
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	got := r.restore(t, out["id"].(uuid.UUID))
	cp := uuid.MustParse(got.Copies[r.notes.String()])
	ds, _ := deploys.RunningOf(ctx, r.pool, r.d.Box, cp)
	routes, err := domains.Routes(ctx, r.pool, r.server, []proto.DesiredService{*ds})
	if err != nil || len(routes) != 1 {
		t.Fatalf("routes = %+v, %v", routes, err)
	}
	ba := routes[0].BasicAuth
	if ba == nil || ba.Username != "restore" || bcrypt.CompareHashAndPassword([]byte(ba.PasswordHash), []byte(out["password"].(string))) != nil {
		t.Fatalf("basic auth = %+v", ba)
	}
	if routes[0].Hosts[0] != got.Address {
		t.Fatalf("route host %q, restore address %q", routes[0].Hosts[0], got.Address)
	}
}

func TestPasswordReturnedOnce(t *testing.T) {
	r := newRestoreWorld(t)
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	pw, _ := out["password"].(string)
	if len(pw) != 20 {
		t.Fatalf("password = %q", pw)
	}
	raw, _ := json.Marshal(r.restore(t, out["id"].(uuid.UUID)))
	if strings.Contains(string(raw), pw) || strings.Contains(string(raw), "$2a$") {
		t.Fatalf("the restore carries the password: %s", raw)
	}
}

func TestUntouchedCopyRemovedAfter24h(t *testing.T) {
	r := newRestoreWorld(t)
	ctx := context.Background()
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	id := out["id"].(uuid.UUID)
	r.tick(t, r.now.Add(23*time.Hour))
	if s := r.restore(t, id).State; s != "ready" {
		t.Fatalf("state at 23 hours = %s", s)
	}
	r.tick(t, r.now.Add(2*time.Hour))
	r.d.WaitRestores()
	if s := r.restore(t, id).State; s != "discarded" {
		t.Fatalf("state at 25 hours = %s", s)
	}
	var n int
	_ = r.pool.QueryRow(ctx, `select count(*) from services where restore_of is not null`).Scan(&n)
	if n != 0 {
		t.Fatalf("copies left = %d", n)
	}
	removed := false
	for _, j := range r.f.sent {
		if j.Kind == proto.JobVolumeRemove && len(j.Backup.Volumes) > 0 {
			removed = true
		}
	}
	if !removed {
		t.Fatal("the copies' volumes were not removed")
	}
}

func TestDiscardRemovesCopies(t *testing.T) {
	r := newRestoreWorld(t)
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	id := out["id"].(uuid.UUID)
	if _, err := r.exec(t, developer, "backup.restore.discard", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	r.d.WaitRestores()
	if s := r.restore(t, id).State; s != "discarded" {
		t.Fatalf("state = %s", s)
	}
}

func TestRestoreRefusedForViewer(t *testing.T) {
	r := newRestoreWorld(t)
	if _, err := r.exec(t, viewer, "backup.restore.start", map[string]any{"serviceId": r.notes, "storageId": r.st, "at": r.now, "parts": []string{"volumes"}}); err == nil {
		t.Fatal("a viewer started a restore")
	}
}

func TestRestoreNeedsDeployedService(t *testing.T) {
	r := newRestoreWorld(t)
	_, err := r.exec(t, developer, "backup.restore.start", map[string]any{"serviceId": r.app, "storageId": r.st, "at": r.now, "parts": []string{"settings"}})
	if err == nil || !strings.Contains(err.Error(), "deployed") {
		t.Fatalf("restore of a never-deployed service = %v", err)
	}
}

// A point from before an earlier apply holds its files under the volume
// names of that time; the restore reads them under those names, into new
// volumes named after today's.
func TestRestoreFromBeforeAnEarlierApply(t *testing.T) {
	r := newRestoreWorld(t)
	ctx := context.Background()
	old := deploys.VolumeName(r.env, "data")
	now := old + "-rabcdef" // an earlier apply switched the live app to this
	ds := proto.DesiredService{ID: r.notes.String(), Name: "notes", Image: "ghcr.io/org/notes:v1", Network: deploys.NetworkName(r.env),
		Aliases: []string{"notes"}, Volumes: []proto.Mount{{Volume: now, Path: "/data"}}, Replicas: 1}
	if err := deploys.SaveRunning(ctx, r.pool, r.d.Box, r.ws, r.notes, ds); err != nil {
		t.Fatal(err)
	}
	r.start(t, map[string]any{"parts": []string{"volumes"}})
	for _, j := range r.f.sent {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && len(j.Backup.Into.Volumes) > 0 {
			to, ok := j.Backup.Into.Volumes[old]
			if !ok || !strings.HasPrefix(to, now+"-r") {
				t.Fatalf("restore maps %v (want %s -> %s-r...)", j.Backup.Into.Volumes, old, now)
			}
			return
		}
	}
	t.Fatal("no files restore was sent")
}

// #866: Stop while a restore prepares ends its work: the restore job on the
// server is told to stop, the restore ends discarded (never failed or ready
// over it), its copies and new volumes go, and the live service is untouched.
func TestStopWhilePreparing(t *testing.T) {
	r := newRestoreWorld(t)
	ctx := context.Background()
	var before string
	if err := r.pool.QueryRow(ctx, `select settings::text from services where id = $1`, r.notes).Scan(&before); err != nil {
		t.Fatal(err)
	}
	r.f.mu.Lock()
	r.f.restoreGate = make(chan struct{})
	r.f.mu.Unlock()
	out, err := r.exec(t, developer, "backup.restore.start", map[string]any{"serviceId": r.notes, "storageId": r.st, "at": r.now, "parts": []string{"volumes"}})
	if err != nil {
		t.Fatal(err)
	}
	id := out["id"].(uuid.UUID)
	deadline := time.Now().Add(10 * time.Second)
	for {
		r.f.mu.Lock()
		n := len(r.f.held)
		r.f.mu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the restore never started restoring into the copy")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if s := r.restore(t, id).State; s != "preparing" {
		t.Fatalf("state = %s, want preparing", s)
	}
	if _, err := r.exec(t, developer, "backup.restore.discard", map[string]any{"id": id}); err != nil {
		t.Fatalf("Stop while preparing: %v", err)
	}
	r.d.WaitRestores()
	if s := r.restore(t, id).State; s != "discarded" {
		t.Fatalf("state = %s, want discarded", s)
	}
	r.f.mu.Lock()
	held := r.f.held[0]
	cancelled, removed := false, false
	for _, j := range r.f.sent {
		if j.Kind == proto.JobCancel && j.Target == held {
			cancelled = true
		}
		if j.Kind == proto.JobVolumeRemove && len(j.Backup.Volumes) > 0 {
			removed = true
		}
	}
	r.f.mu.Unlock()
	if !cancelled {
		t.Fatal("the restore job on the server was not told to stop")
	}
	if !removed {
		t.Fatal("the copy's new volumes were not removed")
	}
	var copies int
	_ = r.pool.QueryRow(ctx, `select count(*) from services where restore_of is not null`).Scan(&copies)
	if copies != 0 {
		t.Fatalf("%d copies left", copies)
	}
	var after string
	_ = r.pool.QueryRow(ctx, `select settings::text from services where id = $1`, r.notes).Scan(&after)
	if after != before {
		t.Fatalf("the live service changed: %s, was %s", after, before)
	}
}

// #1268: a restore whose tables came back without their own owners says so
// on its review screen (a check that did not pass) and in Activity, before
// Apply; roles made without a login are said too.
func TestRestoreSaysWhenTheOwnersWereNotKept(t *testing.T) {
	r := newRestoreWorld(t)
	r.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore {
			res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}
			if j.Backup.Into != nil && j.Backup.Into.Database != nil {
				res.Backup.Tables = []proto.Count{{Name: "orders", N: 3}}
				res.Backup.Owners, res.Backup.OwnersWhy = proto.OwnersNone, "the app's own roles could not be made (permission denied to create role)"
			}
			return res, true
		}
		return proto.JobResult{}, false
	}
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	got := r.restore(t, out["id"].(uuid.UUID))
	if got.State != "ready" {
		t.Fatalf("restore = %+v", got)
	}
	var owners *backups.Check
	for i, c := range got.Checks {
		if c.Name == "notes-db keeps its tables' owners" {
			owners = &got.Checks[i]
		}
	}
	want := "Restored without the app's own owners: the app's own roles could not be made (permission denied to create role). Its own database user may not reach these tables."
	if owners == nil || owners.OK || owners.Detail != want {
		t.Fatalf("checks = %+v", got.Checks)
	}
	var n int
	_ = r.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and action = 'backup.restore.owners'
		and summary = $2`, r.ws, "notes-db, in the test copy: "+want).Scan(&n)
	if n != 1 {
		t.Fatalf("activity entries = %d", n)
	}
}

func TestRestoreSaysRolesMadeWithoutALogin(t *testing.T) {
	r := newRestoreWorld(t)
	r.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore {
			res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}
			if j.Backup.Into != nil && j.Backup.Into.Database != nil {
				res.Backup.Owners, res.Backup.NoLogin = proto.OwnersKept, []string{"reporter"}
			}
			return res, true
		}
		return proto.JobResult{}, false
	}
	out := r.start(t, map[string]any{"parts": []string{"volumes"}})
	got := r.restore(t, out["id"].(uuid.UUID))
	for _, c := range got.Checks {
		if c.Name == "notes-db keeps its tables' owners" {
			if !c.OK || !strings.Contains(c.Detail, "Made without a login") || !strings.Contains(c.Detail, "reporter") {
				t.Fatalf("check = %+v", c)
			}
			// Said in Activity too: the check passes, and a replace-with-
			// backup goes on without anyone looking at it (#1290).
			var n int
			_ = r.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and action = 'backup.restore.owners'
				and summary like '%Made without a login%reporter%'`, r.ws).Scan(&n)
			if n != 1 {
				t.Fatalf("activity entries = %d", n)
			}
			return
		}
	}
	t.Fatalf("checks = %+v", got.Checks)
}
