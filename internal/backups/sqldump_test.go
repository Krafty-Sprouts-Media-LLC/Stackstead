package backups_test

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// sqlPart makes an app part on image with a volume at path.
func sqlPart(t *testing.T, x *sched, name, image, path string) uuid.UUID {
	t.Helper()
	s, err := x.exec(t, owner, "service.create", map[string]any{"environmentId": x.env, "kind": "app", "name": name,
		"image": image, "tag": "11.4", "settings": map[string]any{"port": 3306, "volumes": []map[string]any{{"name": "data", "path": path}}}})
	if err != nil {
		t.Fatal(err)
	}
	return s["id"].(uuid.UUID)
}

// volumesJob is the volumes backup job sent for service id, or nil.
func volumesJob(x *sched, id uuid.UUID) *proto.BackupJob {
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackup && j.Backup != nil && len(j.Backup.Parts) == 1 && j.Backup.Parts[0] == "volumes" &&
			strings.Contains(strings.Join(j.Backup.Tags, " "), "service:"+id.String()) {
			return j.Backup
		}
	}
	return nil
}

// #1428: a MariaDB app part's volumes backup asks the helper to dump it
// first; dumped, it is Covered with no "copied while it ran" note.
func TestMariaDBAppPartIsDumpedBeforeItsFiles(t *testing.T) {
	x := newSched(t)
	id := sqlPart(t, x, "wp-db", "mariadb", "/var/lib/mysql")
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" && j.Backup.Dump != nil {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"},
				SQLite: true, LiveDB: "MySQL", Dumped: proto.DumpedDump}}, true
		}
		return proto.JobResult{}, false
	}
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	b := volumesJob(x, id)
	if b == nil || b.Dump == nil || b.Dump.Engine != "mysql" || b.Dump.Path != "/var/lib/mysql" {
		t.Fatalf("the volumes job asks for no dump: %+v", b)
	}
	c := x.coverage(t, id)
	if c.Dump != backups.DumpDone || c.State != backups.StateCovered {
		t.Fatalf("dump %q, state %q (%s), want dumped and covered", c.Dump, c.State, c.Reason)
	}
	if c.LiveDB != "" || c.SQLite {
		t.Fatalf("a dumped part still carries the copied-while-running note: %q", c.LiveDB)
	}
}

// An older helper copies the files and dumps nothing: that copy may not
// restore, so Coverage does not call it Covered.
func TestMariaDBAppPartNotDumpedIsNotCovered(t *testing.T) {
	x := newSched(t)
	id := sqlPart(t, x, "wp-db", "mariadb", "/var/lib/mysql")
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"}, SQLite: true, LiveDB: "MySQL"}}, true
		}
		return proto.JobResult{}, false
	}
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	c := x.coverage(t, id)
	if c.Dump != backups.DumpMissing || c.State == backups.StateCovered {
		t.Fatalf("dump %q, state %q: a copy with no dump is called covered", c.Dump, c.State)
	}
	if !strings.Contains(c.Reason, "may not restore") || !strings.Contains(c.Reason, "helper") {
		t.Fatalf("reason = %q", c.Reason)
	}
}

// Only a MySQL or MariaDB image with its data folder on a volume is asked
// to dump; an ordinary app's files are copied as before.
func TestOnlySQLPartsAreAskedToDump(t *testing.T) {
	x := newSched(t)
	wp := sqlPart(t, x, "wp", "wordpress", "/var/www/html")
	odd := sqlPart(t, x, "db-no-data-volume", "mysql", "/backups")
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	for name, id := range map[string]uuid.UUID{"wordpress": wp, "mysql without its data folder": odd} {
		b := volumesJob(x, id)
		if b == nil {
			t.Fatalf("%s: no volumes backup was sent", name)
		}
		if b.Dump != nil {
			t.Fatalf("%s is asked to dump: %+v", name, b.Dump)
		}
	}
}

// #1428 review: an undo point is whatever is there now. It is never asked
// to dump, so a database too damaged to dump can still be restored over.
func TestUndoPointOfASQLPartAsksForNoDump(t *testing.T) {
	a := newApplyWorld(t)
	id := a.ready(t, []string{"volumes"})
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx, `update services set image = 'mariadb', live_image = 'mariadb', kind = 'app',
		settings = settings || '{"volumes":[{"name":"data","path":"/var/lib/mysql"}]}',
		live_settings = live_settings || '{"volumes":[{"name":"data","path":"/var/lib/mysql"}]}' where id = $1`, a.notes); err != nil {
		t.Fatal(err)
	}
	if got := a.apply(t, id); got.State != "applied" {
		t.Fatalf("restore = %+v", got)
	}
	undo := 0
	for _, j := range a.f.sent {
		if j.Kind != proto.JobBackup || j.Backup == nil || !slices.Contains(j.Backup.Tags, "undo") {
			continue
		}
		undo++
		if j.Backup.Dump != nil {
			t.Fatalf("an undo point asks for a dump: %+v", j.Backup.Dump)
		}
	}
	if undo == 0 {
		t.Fatal("no undo point was taken")
	}
}

// #1559: a PostgreSQL app part is dumped before its files too, at each
// image's own data folder; dumped, it is Covered with no note.
func TestPostgresAppPartIsDumpedBeforeItsFiles(t *testing.T) {
	for image, p := range map[string]string{
		"postgres":           "/var/lib/postgresql/data",
		"pgvector/pgvector":  "/var/lib/postgresql",
		"bitnami/postgresql": "/bitnami/postgresql",
	} {
		t.Run(image, func(t *testing.T) {
			x := newSched(t)
			id := sqlPart(t, x, "pg", image, p)
			helperAt(t, x, "1.11.0")
			x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
				if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" && j.Backup.Dump != nil {
					return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"},
						SQLite: true, LiveDB: "PostgreSQL", Dumped: proto.DumpedDump}}, true
				}
				return proto.JobResult{}, false
			}
			for i := range 4 {
				x.tick(t, at(2, i))
			}
			b := volumesJob(x, id)
			if b == nil || b.Dump == nil || b.Dump.Engine != "postgres" || b.Dump.Path != p {
				t.Fatalf("the volumes job asks for no postgres dump: %+v", b)
			}
			c := x.coverage(t, id)
			if c.Dump != backups.DumpDone || c.State != backups.StateCovered {
				t.Fatalf("dump %q, state %q (%s), want dumped and covered", c.Dump, c.State, c.Reason)
			}
			if c.LiveDB != "" || c.SQLite {
				t.Fatalf("a dumped part still carries the copied-while-running note: %q", c.LiveDB)
			}
		})
	}
}

// A dumped PostgreSQL part whose volume also holds another engine's files
// keeps that note: the dump made only PostgreSQL safe.
func TestPostgresDumpKeepsAnotherEnginesNote(t *testing.T) {
	x := newSched(t)
	helperAt(t, x, "1.11.0")
	id := sqlPart(t, x, "pg", "postgres", "/var/lib/postgresql/data")
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"},
				SQLite: true, LiveDB: "MySQL", Dumped: proto.DumpedDump}}, true
		}
		return proto.JobResult{}, false
	}
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	if c := x.coverage(t, id); c.LiveDB != "MySQL" {
		t.Fatalf("live db note = %q, want MySQL kept", c.LiveDB)
	}
}

// Images that only look like PostgreSQL, or keep no data folder on a
// volume, are not asked to dump.
func TestPostgresLookalikesAreNotAskedToDump(t *testing.T) {
	for name, c := range map[string][2]string{
		"exporter":                  {"prometheuscommunity/postgres-exporter", "/var/lib/postgresql/data"},
		"pgbouncer":                 {"edoburu/pgbouncer", "/var/lib/postgresql"},
		"postgres without its data": {"postgres", "/backups"},
	} {
		t.Run(name, func(t *testing.T) {
			x := newSched(t)
			id := sqlPart(t, x, "p", c[0], c[1])
			helperAt(t, x, "1.11.0")
			for i := range 4 {
				x.tick(t, at(2, i))
			}
			b := volumesJob(x, id)
			if b == nil {
				t.Fatal("no volumes backup was sent")
			}
			if b.Dump != nil {
				t.Fatalf("asked to dump: %+v", b.Dump)
			}
		})
	}
}

// helperAt records the world's helper as this version.
func helperAt(t *testing.T, x *sched, version string) {
	t.Helper()
	if _, err := x.pool.Exec(context.Background(), `update servers set agent_version = nullif($2, '') where id = $1`, x.server, version); err != nil {
		t.Fatal(err)
	}
}

// #1559 review: helpers 1.9 and 1.10 dump MySQL only and would fail a
// PostgreSQL dump, so only a helper of 1.11 or later (a release candidate
// or a development build included) is asked; an older one copies files.
func TestPostgresDumpIsAskedOnlyOfNewHelpers(t *testing.T) {
	for version, want := range map[string]bool{
		"1.11.0": true, "v1.11.2": true, "1.11.0-rc.1": true, "2.0.0": true, "dev": true,
		"1.10.0": false, "1.9.2": false, "": false, "garbage": false,
	} {
		t.Run(cmp.Or(version, "unknown"), func(t *testing.T) {
			x := newSched(t)
			helperAt(t, x, version)
			id := sqlPart(t, x, "pg", "postgres", "/var/lib/postgresql/data")
			for i := range 4 {
				x.tick(t, at(2, i))
			}
			b := volumesJob(x, id)
			if b == nil {
				t.Fatal("no volumes backup was sent")
			}
			if got := b.Dump != nil; got != want {
				t.Fatalf("helper %q: asked to dump %v, want %v", version, got, want)
			}
		})
	}
	// MySQL is asked of any helper, as before: 1.9 and later dump it.
	x := newSched(t)
	helperAt(t, x, "1.10.0")
	id := sqlPart(t, x, "db", "mariadb", "/var/lib/mysql")
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	if b := volumesJob(x, id); b == nil || b.Dump == nil {
		t.Fatalf("a MariaDB part on a 1.10 helper is not asked to dump: %+v", b)
	}
}

// #1561 item 1: a PostgreSQL app part on a helper older than 1.11 is
// copied as files without a dump; Coverage does not call that Covered and
// says to update the helper, as for MySQL on a helper too old to dump.
func TestPostgresPartOnAnOldHelperIsNotCovered(t *testing.T) {
	x := newSched(t)
	helperAt(t, x, "1.10.0")
	id := sqlPart(t, x, "pg", "postgres", "/var/lib/postgresql/data")
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"}, SQLite: true, LiveDB: "PostgreSQL"}}, true
		}
		return proto.JobResult{}, false
	}
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	c := x.coverage(t, id)
	if c.Dump != backups.DumpMissing || c.State == backups.StateCovered || !strings.Contains(c.Reason, "Update this server's helper") {
		t.Fatalf("dump %q, state %q (%s): a copy with no dump is called covered", c.Dump, c.State, c.Reason)
	}
	// An ordinary app on the same old helper is not touched.
	y := newSched(t)
	helperAt(t, y, "1.10.0")
	wp := sqlPart(t, y, "wp", "wordpress", "/var/www/html")
	for i := range 4 {
		y.tick(t, at(2, i))
	}
	if c := y.coverage(t, wp); c.Dump != "" {
		t.Fatalf("an ordinary app got dump %q", c.Dump)
	}
}

// #2061: a ClickHouse app part is backed up with ClickHouse's own BACKUP
// before its files are copied, asked only of helpers from 2.3.1, and its
// Coverage names the backup's file.
func TestClickHouseAppPartIsBackedUpBeforeItsFiles(t *testing.T) {
	x := newSched(t)
	id := sqlPart(t, x, "clickhouse", "clickhouse/clickhouse-server", "/var/lib/clickhouse")
	helperAt(t, x, "2.3.1")
	x.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Parts[0] == "volumes" && j.Backup.Dump != nil {
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{"volumes": "a1b2c3d4"},
				LiveDB: "ClickHouse", Dumped: proto.DumpedDump}}, true
		}
		return proto.JobResult{}, false
	}
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	b := volumesJob(x, id)
	if b == nil || b.Dump == nil || b.Dump.Engine != "clickhouse" || b.Dump.Path != "/var/lib/clickhouse" {
		t.Fatalf("the volumes job asks for no clickhouse backup: %+v", b)
	}
	c := x.coverage(t, id)
	if c.Dump != backups.DumpDone || c.State != backups.StateCovered || c.LiveDB != "" {
		t.Fatalf("dump %q, state %q (%s), note %q; want dumped and covered with no note", c.Dump, c.State, c.Reason, c.LiveDB)
	}
	if c.DumpFile != "backups/stackstead-dump.zip" {
		t.Fatalf("dump file %q", c.DumpFile)
	}
}

func TestClickHouseBackupIsAskedOnlyOfNewHelpers(t *testing.T) {
	for version, want := range map[string]bool{
		"2.3.1": true, "v2.3.2": true, "2.3.1-rc.1": true, "2.4.0": true, "dev": true,
		"2.3.0": false, "1.11.0": false, "": false, "garbage": false,
	} {
		t.Run(cmp.Or(version, "unknown"), func(t *testing.T) {
			x := newSched(t)
			helperAt(t, x, version)
			id := sqlPart(t, x, "clickhouse", "clickhouse/clickhouse-server", "/var/lib/clickhouse")
			for i := range 4 {
				x.tick(t, at(2, i))
			}
			b := volumesJob(x, id)
			if b == nil {
				t.Fatal("no volumes backup was sent")
			}
			if got := b.Dump != nil; got != want {
				t.Fatalf("helper %q: asked to back up first %v, want %v", version, got, want)
			}
		})
	}
	// An image named clickhouse that is not the server holds no data.
	x := newSched(t)
	helperAt(t, x, "2.3.1")
	id := sqlPart(t, x, "exporter", "f1yegor/clickhouse-exporter", "/var/lib/clickhouse")
	for i := range 4 {
		x.tick(t, at(2, i))
	}
	if b := volumesJob(x, id); b == nil || b.Dump != nil {
		t.Fatalf("a ClickHouse lookalike is asked to back up first: %+v", b)
	}
}
