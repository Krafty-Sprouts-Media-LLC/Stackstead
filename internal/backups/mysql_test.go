// Tests for what a MariaDB or MySQL backup records (#96, decision 0020
// section 2): its counts per database, kept with the run, and the restore
// test's comparison with what a copy holds.
package backups_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRunStoresObjects(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st := w.storage(t, "b2")
	r := backups.Run{WorkspaceID: w.ws, ServiceID: w.app, StorageID: st.ID, ServerID: w.server, Part: "database", Trigger: "manual"}
	if _, err := backups.QueueRun(ctx, w.pool, &r); err != nil {
		t.Fatal(err)
	}
	objects := []proto.DBObjects{{Database: "shop", Tables: 3, Views: 1, Triggers: 2, NotTransactional: []string{"hits"}}}
	if err := backups.SetSaved(ctx, w.pool, r.ID, "tables", 3); err != nil {
		t.Fatal(err)
	}
	if err := backups.SetSavedObjects(ctx, w.pool, r.ID, objects); err != nil {
		t.Fatal(err)
	}
	got, known, err := backups.SavedOf(ctx, w.pool, r.ID)
	if err != nil || !known || got.Tables != 3 || !reflect.DeepEqual(got.Objects, objects) {
		t.Fatalf("SavedOf = %+v %v %v", got, known, err)
	}
}

func TestObjectsDiffer(t *testing.T) {
	saved := &proto.BackupSaved{Tables: 3, Objects: []proto.DBObjects{
		{Database: "shop", Tables: 2, Views: 1, Procedures: 1, Functions: 1, Triggers: 1, Events: 1},
		{Database: "extra", Tables: 1},
	}}
	same := []proto.DBObjects{saved.Objects[1], saved.Objects[0], {Database: "made-since", Tables: 9}}
	if why := backups.ObjectsDiffer(same, saved); why != "" {
		t.Fatalf("the same objects differ: %s", why)
	}
	lost := []proto.DBObjects{{Database: "shop", Tables: 2, Views: 1, Procedures: 1, Functions: 1, Triggers: 0, Events: 1}, saved.Objects[1]}
	if why := backups.ObjectsDiffer(lost, saved); !strings.Contains(why, "shop has 0 triggers; its backup had 1") {
		t.Fatalf("a lost trigger = %q", why)
	}
	if why := backups.ObjectsDiffer(saved.Objects[:1], saved); !strings.Contains(why, "extra is missing") {
		t.Fatalf("a lost database = %q", why)
	}
	// A backup with no counts of its own (PostgreSQL, or older) compares nothing.
	if backups.ObjectsDiffer(nil, &proto.BackupSaved{Tables: 2}) != "" || backups.ObjectsDiffer(nil, nil) != "" {
		t.Fatal("compared without counts")
	}
}

// mysqlTestWorld turns the restore world's database into a MariaDB part
// with a large memory limit and one linked app user, and its newest backup
// into one that recorded counts per database. The helper answers a
// restore with triggers triggers, and keeps what each restore job asked
// and the copy's server options then.
type mysqlWorld struct {
	*testWorld
	triggers int64
	jobs     []proto.Job
	commands [][]string
}

func newMySQLWorld(t *testing.T) *mysqlWorld {
	t.Helper()
	w := &mysqlWorld{testWorld: newTestWorld(t)}
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `update services set image = 'mariadb', tag = '12.3',
		settings = '{"memoryBytes": 8589934592, "database":{"engine":"mariadb","version":"12.3"}}' where id = $1`, w.db); err != nil {
		t.Fatal(err)
	}
	if err := backups.SetSavedObjects(ctx, w.pool, w.runID, []proto.DBObjects{{Database: "notes", Tables: 4, Triggers: 1}}); err != nil {
		t.Fatal(err)
	}
	// The app's own user, made, its link holding its database.
	uid := uuid.Must(uuid.NewV7())
	sealed, err := w.d.Box.Seal([]byte("Pw1234567890abcdefgh"), "database_users:"+uid.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed, made_at)
		values ($1, $2, $3, $4, 'notes_web', $5, now())`, uid, w.ws, w.db, w.notes, sealed); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update database_links set databases = '{notes}' where database_id = $1 and service_id = $2`, w.db, w.notes); err != nil {
		t.Fatal(err)
	}
	answer := w.f.answer
	w.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil && j.Backup.Into.Database.Engine == "mariadb" {
			w.jobs = append(w.jobs, j)
			if ds, _ := deploys.RunningOf(ctx, w.pool, w.d.Box, uuid.MustParse(j.Backup.Into.Database.ServiceID)); ds != nil {
				w.commands = append(w.commands, ds.Command)
			}
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{
				Tables: []proto.Count{{Name: "notes/a", N: 1}, {Name: "notes/b", N: 1}, {Name: "notes/c", N: 1}, {Name: "notes/d", N: 1}},
				Saved:  &proto.BackupSaved{Tables: 4, Objects: []proto.DBObjects{{Database: "notes", Tables: 4, Triggers: w.triggers}}}}}, true
		}
		return answer(s, j)
	}
	return w
}

// The restore test of a MariaDB part makes the app's user again in the
// copy, runs the copy with options for its own memory, and compares the
// copy's counts per database with the backup's.
func TestMySQLRestoreTest(t *testing.T) {
	w := newMySQLWorld(t)
	w.triggers = 1
	if res := w.runDB(t); res.State != backups.TestPassed {
		t.Fatalf("result = %+v", res)
	}
	if len(w.jobs) != 1 || len(w.commands) != 1 {
		t.Fatalf("restore jobs = %d, copies = %d", len(w.jobs), len(w.commands))
	}
	u := w.jobs[0].Backup.Into.Users
	if len(u) != 1 || u[0].Name != "notes_web" || u[0].Password != "Pw1234567890abcdefgh" || !reflect.DeepEqual(u[0].Databases, []string{"notes"}) {
		t.Fatalf("users = %+v", u)
	}
	if cmd := strings.Join(w.commands[0], " "); !strings.HasPrefix(cmd, "mariadbd ") || !strings.Contains(cmd, "--innodb-buffer-pool-size=268435456") {
		t.Fatalf("the copy runs %q", cmd)
	}
	w.triggers = 0
	if res := w.runDB(t); res.State != backups.TestFailed || !strings.Contains(res.Reason, "0 triggers; its backup had 1") {
		t.Fatalf("a lost trigger = %+v", res)
	}
}
