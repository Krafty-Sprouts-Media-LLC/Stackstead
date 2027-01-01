// Tests for a database's update within its major version (#710): refused
// when nothing newer is known and for developers; an admin's update takes a
// snapshot first, deploys the tag pinned to the newer image with the live
// settings, and says in Activity how it ended; Not now puts it off.
package deploys_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestUpdateWithinTheMajor(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	// One made since 1.11.4 is pinned to its Debian release; an older one is
	// pinned first (dbupdate_pin_test.go, #1656).
	if _, err := f.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,base}', '"trixie"'),
		live_settings = jsonb_set(live_settings, '{database,base}', '"trixie"') where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	admin := dev
	admin.Role = tenancy.RoleAdmin

	if _, err := f.call(admin, "database.update", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("updated with nothing newer known")
	}
	if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18@sha256:aa')`, db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(dev, "database.update", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("a developer updated a database")
	}
	out, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	// The deploy says what it is, from and to, with no commit, and only the
	// database changes (#1638).
	if d.Label != "Update PostgreSQL 18.1 → 18.2" || d.CommitSHA != "" || len(d.ServiceIDs) != 1 || d.ServiceIDs[0] != db {
		t.Fatalf("deploy label %q, commit %q, parts %v", d.Label, d.CommitSHA, d.ServiceIDs)
	}
	steps := h.kinds()
	snap, start := slices.Index(steps, "snapshot"), slices.Index(steps, "start")
	if snap < 0 || start < 0 || snap > start {
		t.Fatalf("steps = %v, want a snapshot before the start", steps)
	}
	des := h.lastDesired()
	if len(des.Services) != 1 || des.Services[0].Image != "postgres:18@sha256:aa" {
		t.Fatalf("desired = %+v", des.Services)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	if s.LiveTag != "18@sha256:aa" {
		t.Fatalf("live tag = %s", s.LiveTag)
	}
	// How it ended is said once the deploy is done.
	deadline := time.Now().Add(5 * time.Second)
	var summary string
	for time.Now().Before(deadline) {
		_ = f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.update' order by at desc limit 1`, f.ws).Scan(&summary)
		if strings.HasPrefix(summary, "Updated") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if summary != "Updated db from PostgreSQL 18.1 to 18.2." {
		t.Fatalf("activity = %q", summary)
	}
	// Not now puts the newest off.
	if _, err := f.call(admin, "database.update.dismiss", map[string]any{"databaseId": db}); err != nil {
		t.Fatal(err)
	}
	var dismissed string
	_ = f.pool.QueryRow(ctx, `select dismissed from database_versions where service_id = $1`, db).Scan(&dismissed)
	if dismissed != "18.2" {
		t.Fatalf("dismissed = %q", dismissed)
	}

	// #1764: rolling back across an update brings the older image back, by
	// its digest.
	run := func(action string, in map[string]any) {
		t.Helper()
		out, err := f.call(admin, action, in)
		if err != nil {
			t.Fatal(err)
		}
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
			t.Fatalf("%s = %+v %v", action, d, err)
		}
	}
	runs := func() string {
		s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
		return s.LiveTag
	}
	update := func() {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `update database_versions set running = '18.2', newest = '18.3', newest_ref = '18@sha256:bb', dismissed = '' where service_id = $1`, db); err != nil {
			t.Fatal(err)
		}
		run("database.update", map[string]any{"databaseId": db})
		if runs() != "18@sha256:bb" {
			t.Fatalf("after the second update it runs %s", runs())
		}
	}
	update()
	run("deploy.rollback", map[string]any{"deploymentId": d.ID})
	if runs() != "18@sha256:aa" || h.lastDesired().Services[0].Image != "postgres:18@sha256:aa" {
		t.Fatalf("rolled back to %s", runs())
	}
	// A deploy that did not record which image its tag was then can't bring
	// it back: the database stays as it is, and Activity says so.
	update()
	if _, err := f.pool.Exec(ctx, `update deployments set snapshot = jsonb_set(snapshot, array[$2::text, 'tag'], '"18"') where id = $1`, d.ID, db); err != nil {
		t.Fatal(err)
	}
	run("deploy.rollback", map[string]any{"deploymentId": d.ID})
	if runs() != "18@sha256:bb" {
		t.Fatalf("with no digest recorded it runs %s", runs())
	}
	var said int
	_ = f.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and action = 'deploy.rollback' and summary like '%db keeps the version it runs%'`, f.ws).Scan(&said)
	if said != 1 {
		t.Fatal("Activity does not say the database kept its version")
	}
}

// MariaDB and MySQL update within their line (decision 0020, section 5): the
// newer patch of the same image, with no PostgreSQL snapshot first.
// mariaDB adds a running MariaDB 12.3 database with 12.3.2 out.
func mariaDB(t *testing.T, f *fixture, name string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	db := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, status, settings, live_settings, live_image, live_tag)
		values ($1, $2, $3, 'database', $4, 'mariadb', '12.3', 'running', $5, $5, 'mariadb', '12.3')`, db, f.ws, f.env, name,
		`{"replicas": 1, "oneCopyAtATime": true, "port": 3306, "database": {"engine": "mariadb", "version": "12.3"}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '12.3.1', '12.3.2', '12.3@sha256:aa')`, db); err != nil {
		t.Fatal(err)
	}
	return db
}

// backingEngine is newEngine with backups before an update: each call
// answers with the next of answers (nil once they run out), and records
// whether the newer image had already been sent to the server.
type backingEngine struct {
	mu      sync.Mutex
	answers []error
	calls   []uuid.UUID
	late    bool // a call came after the newer image was sent
}

func newBackingEngine(t *testing.T, f *fixture, b *backingEngine) (*deploys.Engine, *fakeHelper) {
	t.Helper()
	h := newHelper()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		BackupFirst: func(_ context.Context, ws, db uuid.UUID) error {
			h.mu.Lock()
			for _, d := range h.desired {
				for _, s := range d.Services {
					if strings.Contains(s.Image, "@sha256:aa") {
						b.late = true
					}
				}
			}
			h.mu.Unlock()
			b.mu.Lock()
			defer b.mu.Unlock()
			if ws != f.ws {
				return errors.New("wrong workspace")
			}
			b.calls = append(b.calls, db)
			if len(b.answers) == 0 {
				return nil
			}
			err := b.answers[0]
			b.answers = b.answers[1:]
			return err
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	return e, h
}

// A MariaDB update takes the database's normal backup first and waits for
// it, before the newer image is sent; no PostgreSQL snapshot (review of
// #1489).
func TestUpdateMariaDBWithinItsLine(t *testing.T) {
	f := setup(t)
	b := &backingEngine{}
	e, h := newBackingEngine(t, f, b)
	ctx := context.Background()
	admin := dev
	admin.Role = tenancy.RoleAdmin
	db := mariaDB(t, f, "shopdb")
	out, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	if steps := h.kinds(); slices.Contains(steps, "snapshot") {
		t.Fatalf("steps = %v, want no PostgreSQL snapshot", steps)
	}
	b.mu.Lock()
	calls, late := b.calls, b.late
	b.mu.Unlock()
	if len(calls) != 1 || calls[0] != db || late {
		t.Fatalf("backups = %v (after the newer image: %v), want one of %s before it", calls, late, db)
	}
	if st, _ := e.Steps().State(ctx, d.ID, "backup:"+db.String()); st != deploys.StepSucceeded {
		t.Fatalf("backup step = %s", st)
	}
	des := h.lastDesired()
	if len(des.Services) != 1 || des.Services[0].Image != "mariadb:12.3@sha256:aa" {
		t.Fatalf("desired = %+v", des.Services)
	}
	deadline := time.Now().Add(5 * time.Second)
	var summary string
	for time.Now().Before(deadline) {
		_ = f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.update' order by at desc limit 1`, f.ws).Scan(&summary)
		if strings.HasPrefix(summary, "Updated") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if summary != "Updated shopdb from MariaDB 12.3.1 to 12.3.2." {
		t.Fatalf("activity = %q", summary)
	}
}

// A backup that fails asks to retry, go on without it, or cancel, and
// nothing is sent to the server while it waits; with no backup policy, it
// asks to go on or cancel, and cancel changes nothing.
func TestUpdateMariaDBAsksWhenTheBackupFails(t *testing.T) {
	f := setup(t)
	b := &backingEngine{answers: []error{errors.New("the storage is full")}}
	e, h := newBackingEngine(t, f, b)
	ctx := context.Background()
	admin := dev
	admin.Role = tenancy.RoleAdmin
	sent := func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, d := range h.desired {
			for _, s := range d.Services {
				if strings.Contains(s.Image, "@sha256:aa") {
					return true
				}
			}
		}
		return false
	}

	db := mariaDB(t, f, "shopdb")
	out := f.must(t, admin, "database.update", map[string]any{"databaseId": db})
	id := out["deploymentId"].(uuid.UUID)
	eventually(t, "the update to ask", func() bool { return f.state(t, id).Status == deploys.StatusWaiting })
	if r := f.state(t, id).Reason; !strings.Contains(r, "the storage is full") || !strings.Contains(r, "Retry the backup, go on without it, or cancel") {
		t.Fatalf("question %q", r)
	}
	if sent() {
		t.Fatal("the newer image was sent while the update waited for its backup")
	}
	f.must(t, admin, "deploy.snapshot_choice", map[string]any{"deploymentId": id, "choice": "retry"})
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, _ := e.Wait(wctx, id); d.Status != deploys.StatusSucceeded {
		t.Fatalf("after retry = %s: %s", d.Status, d.Reason)
	}
	if st, _ := e.Steps().State(ctx, id, "backup:"+db.String()); st != deploys.StepSucceeded {
		t.Fatalf("backup step = %s", st)
	}

	other := mariaDB(t, f, "blogdb")
	b.mu.Lock()
	b.answers = []error{deploys.ErrNoBackupPolicy}
	b.mu.Unlock()
	h.mu.Lock()
	h.desired = h.desired[:0]
	h.mu.Unlock()
	out = f.must(t, admin, "database.update", map[string]any{"databaseId": other})
	id = out["deploymentId"].(uuid.UUID)
	eventually(t, "the second update to ask", func() bool { return f.state(t, id).Status == deploys.StatusWaiting })
	if r := f.state(t, id).Reason; !strings.Contains(r, "blogdb follows no backup policy") || !strings.Contains(r, "Go on without a backup, or cancel") {
		t.Fatalf("question %q", r)
	}
	if err := f.try(admin, "deploy.snapshot_choice", map[string]any{"deploymentId": id, "choice": "retry"}); err == nil {
		t.Fatal("retry was taken with no policy to back up with")
	}
	f.must(t, admin, "deploy.snapshot_choice", map[string]any{"deploymentId": id, "choice": "cancel"})
	if d, _ := e.Wait(wctx, id); d.Status != deploys.StatusCancelled || sent() {
		t.Fatalf("after cancel = %s (newer image sent: %v)", d.Status, sent())
	}
}
