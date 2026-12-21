package agent_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1428: a MySQL or MariaDB app part is dumped in its own container before
// its files are copied; the password stays inside the container.
func TestBackupVolumesDumpsMySQLFirst(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execOut = func([]string) (string, bool) { return "", true }
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	if res.Backup.Dumped != proto.DumpedDump {
		t.Fatalf("dumped = %q, want %q", res.Backup.Dumped, proto.DumpedDump)
	}
	cmd := h.d.findExec("mariadb-dump")
	if cmd == nil {
		t.Fatal("nothing was dumped")
	}
	if cmd[0] != "sh" || cmd[len(cmd)-1] != "/var/lib/mysql" {
		t.Fatalf("dump command = %q", cmd)
	}
	script := cmd[2]
	for _, want := range []string{"--single-transaction", "--routines", "--events", "--triggers", "Dump completed", proto.DumpFile, `MARIADB_ROOT_PASSWORD`, `MYSQL_ROOT_PASSWORD`, "MYSQL_PWD"} {
		if !strings.Contains(script, want) {
			t.Fatalf("the dump script lacks %q", want)
		}
	}
	// The password is read from the container's own environment: no value
	// is ever on the command line, and none is in the job.
	if strings.Contains(script, "--password") || strings.Contains(script, " -p") {
		t.Fatal("the dump script passes a password as an argument")
	}
	// The dump comes before the copy.
	if len(h.f.find("backup")) != 1 {
		t.Fatalf("%d copies, want 1", len(h.f.find("backup")))
	}
}

// A dump that fails makes no restore point: a copy that may not restore
// is never recorded as good.
func TestBackupVolumesDumpFailureFailsTheBackup(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execErr = func(cmd []string) error {
		if strings.Contains(strings.Join(cmd, " "), "mariadb-dump") {
			return errors.New("mariadb-dump: Got error: 1045: Access denied for user 'root'@'localhost'")
		}
		return nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if res.OK {
		t.Fatal("the backup passed although the dump failed")
	}
	if !strings.Contains(res.Message, "could not be dumped") || !strings.Contains(res.Message, "Access denied") {
		t.Fatalf("message = %q", res.Message)
	}
	if len(h.f.find("backup")) != 0 {
		t.Fatal("the files were copied although the dump failed")
	}
	if len(res.Backup.SnapshotIDs) != 0 {
		t.Fatalf("a restore point was recorded: %v", res.Backup.SnapshotIDs)
	}
}

// A stopped part's files are whole: copied without a dump, and said so.
func TestBackupVolumesOfAStoppedMySQLNeedNoDump(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if !res.OK || res.Backup.Dumped != proto.DumpedStopped {
		t.Fatalf("ok %v, dumped %q: %s", res.OK, res.Backup.Dumped, res.Message)
	}
	if h.d.findExec("mariadb-dump") != nil {
		t.Fatal("a stopped part was dumped")
	}
}

// A data folder that is not a plain path never reaches a shell.
func TestBackupVolumesDumpRefusesAnOddPath(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	for _, p := range []string{"var/lib/mysql", "/var/lib/../etc", "/var/lib/mysql\nrm"} {
		res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
			Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: p}})
		if res.OK {
			t.Fatalf("path %q was taken", p)
		}
	}
	if h.d.findExec("mariadb-dump") != nil {
		t.Fatal("an odd path reached the container")
	}
}

func TestSQLImage(t *testing.T) {
	for image, want := range map[string]bool{
		"mariadb": true, "mariadb:11.4": true, "docker.io/library/mysql:8.4": true, "mysql@sha256:abc": true,
		"bitnami/mariadb:11": true, "mysql/mysql-server:8.0": true, "percona:8": true,
		"postgres:18": false, "ghcr.io/acme/mariadb-backup:1": false, "wordpress:6": false, "": false,
	} {
		if got := proto.SQLImage(image); got != want {
			t.Errorf("SQLImage(%q) = %v, want %v", image, got, want)
		}
	}
}

// #1441: the script reads a password kept in a file, checks room first,
// and says plainly when its user has no database to dump.
func TestSQLDumpScriptFollowUps(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execOut = func([]string) (string, bool) { return "", true }
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	script := h.d.findExec("mariadb-dump")[2]
	for _, want := range []string{"_FILE", "not enough free disk", "names no database", "df -Pk"} {
		if !strings.Contains(script, want) {
			t.Fatalf("the dump script lacks %q", want)
		}
	}
}

// A password changed since the part first started is the usual reason a
// dump is refused: the message says what to do.
func TestBackupVolumesDumpAccessDeniedSaysWhatToDo(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execErr = func(cmd []string) error {
		if strings.Contains(strings.Join(cmd, " "), "mariadb-dump") {
			return errors.New("mariadb-dump: Got error: 1045: Access denied for user 'root'@'localhost' (using password: YES)")
		}
		return nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if res.OK || !strings.Contains(res.Message, "changed after the part first started") {
		t.Fatalf("ok %v: %q", res.OK, res.Message)
	}
}

// #1559: a PostgreSQL app part is dumped in its own container with
// pg_dumpall (or pg_dump), password read inside it, before its files.
func TestBackupVolumesDumpsPostgresFirst(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-app-db-1"] = &proto.ContainerState{Name: "ss-app-db-1", ServiceID: "svc1", State: "running"}
	h.d.execOut = func([]string) (string, bool) { return "", true }
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "postgres", Path: "/var/lib/postgresql/data"}})
	if !res.OK || res.Backup.Dumped != proto.DumpedDump {
		t.Fatalf("ok %v, dumped %q: %s", res.OK, res.Backup.Dumped, res.Message)
	}
	cmd := h.d.findExec("pg_dumpall")
	if cmd == nil || cmd[0] != "sh" || cmd[len(cmd)-1] != "/var/lib/postgresql/data" {
		t.Fatalf("dump command = %q", cmd)
	}
	script := cmd[2]
	for _, want := range []string{"pg_dump ", "rolsuper", "dump complete", proto.DumpFile, "POSTGRES_PASSWORD", "POSTGRESQL_POSTGRES_PASSWORD", "_FILE", "PGPASSWORD", "not enough free disk", "127.0.0.1"} {
		if !strings.Contains(script, want) {
			t.Fatalf("the dump script lacks %q", want)
		}
	}
	if strings.Contains(script, "--password") || strings.Contains(script, "mariadb-dump") {
		t.Fatal("the postgres dump script is wrong")
	}
	if len(h.f.find("backup")) != 1 {
		t.Fatalf("%d copies, want 1", len(h.f.find("backup")))
	}
}

// A refused password says what to do, as for MySQL.
func TestBackupVolumesPostgresPasswordSaysWhatToDo(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-app-db-1"] = &proto.ContainerState{Name: "ss-app-db-1", ServiceID: "svc1", State: "running"}
	h.d.execErr = func(cmd []string) error {
		if strings.Contains(strings.Join(cmd, " "), "pg_dumpall") {
			return errors.New(`psql: error: connection to server at "127.0.0.1", port 5432 failed: FATAL:  password authentication failed for user "postgres"`)
		}
		return nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "postgres", Path: "/var/lib/postgresql/data"}})
	if res.OK || !strings.Contains(res.Message, "changed after the part first started") {
		t.Fatalf("ok %v: %q", res.OK, res.Message)
	}
	if len(h.f.find("backup")) != 0 {
		t.Fatal("the files were copied although the dump failed")
	}
}

func TestPGImage(t *testing.T) {
	for image, want := range map[string]bool{
		"postgres": true, "postgres:17-alpine": true, "docker.io/library/postgres:18": true, "bitnami/postgresql:16": true,
		"postgis/postgis:17-3.5": true, "pgvector/pgvector:pg18": true, "timescale/timescaledb:latest-pg17": true,
		"timescale/timescaledb-ha:pg17": true, "postgres@sha256:abc": true,
		"bitnami/postgresql-repmgr:17": true, "supabase/postgres:15.8.1": false, "public.ecr.aws/supabase/postgres:17": false,
		"prometheuscommunity/postgres-exporter": false, "edoburu/pgbouncer": false, "mariadb": false, "": false,
	} {
		if got := proto.PGImage(image); got != want {
			t.Errorf("PGImage(%q) = %v, want %v", image, got, want)
		}
	}
}

// #1441 item 5: a backup job that runs out of time while dumping stops the
// dump inside the container and removes its half-written file; the exec
// ending alone leaves it running there, filling the disk.
func TestCancelledDumpIsStoppedInTheContainer(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execErr = func(cmd []string) error {
		if strings.Contains(strings.Join(cmd, " "), "single-transaction") {
			time.Sleep(300 * time.Millisecond) // past the job's deadline
			return errors.New("signal: killed")
		}
		return nil
	}
	b := proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"}, Repo: repo, Wrapped: h.wrapped,
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}}
	res := h.r.RunJobWith(context.Background(), proto.Job{ID: "j1", Kind: proto.JobBackup, Backup: &b, Timeout: 100 * time.Millisecond},
		func(proto.JobLog) error { return nil })
	if res.OK {
		t.Fatal("a dump cut short passed")
	}
	stop := h.d.findExec("/proc/[0-9]*")
	if stop == nil || stop[len(stop)-1] != "/var/lib/mysql" || !strings.Contains(stop[2], "kill") || !strings.Contains(stop[2], ".stackstead-dump.sql.part") {
		t.Fatalf("the dump was not stopped in the container: %q", stop)
	}
}

// #2061: a ClickHouse app part is backed up with ClickHouse's own BACKUP
// first, signed in from its environment, never on a command line.
func TestBackupVolumesBacksUpClickHouseFirst(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-app-ch-1"] = &proto.ContainerState{Name: "ss-app-ch-1", ServiceID: "svc1", State: "running"}
	h.d.execOut = func([]string) (string, bool) { return "", true }
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "clickhouse", Path: "/var/lib/clickhouse"}})
	if !res.OK || res.Backup.Dumped != proto.DumpedDump {
		t.Fatalf("ok %v, dumped %q: %s", res.OK, res.Backup.Dumped, res.Message)
	}
	cmd := h.d.findExec("BACKUP ALL")
	if cmd == nil || cmd[0] != "sh" || cmd[len(cmd)-1] != "/var/lib/clickhouse" {
		t.Fatalf("backup command = %q", cmd)
	}
	script := cmd[2]
	for _, want := range []string{"clickhouse-client", "BACKUP_CREATED", proto.ClickHouseDumpFile, proto.ClickHouseDumpPart, "CLICKHOUSE_PASSWORD", "_FILE", "not enough free disk", "EXCEPT DATABASES system"} {
		if !strings.Contains(script, want) {
			t.Fatalf("the backup script lacks %q", want)
		}
	}
	if strings.Contains(script, "--password") {
		t.Fatal("the backup script puts the password on a command line")
	}
	if len(h.f.find("backup")) != 1 {
		t.Fatalf("%d copies, want 1", len(h.f.find("backup")))
	}
}

func TestClickHouseImage(t *testing.T) {
	for image, want := range map[string]bool{
		"clickhouse/clickhouse-server": true, "clickhouse/clickhouse-server:26.8": true, "yandex/clickhouse-server:21.3": true,
		"docker.io/clickhouse/clickhouse-server@sha256:abc": true,
		"clickhouse/clickhouse-keeper":                      false, "f1yegor/clickhouse-exporter": false, "clickhouse": false, "postgres": false, "": false,
	} {
		if got := proto.ClickHouseImage(image); got != want {
			t.Errorf("ClickHouseImage(%q) = %v, want %v", image, got, want)
		}
	}
}
